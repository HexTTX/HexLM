package termops

import (
	"errors"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termserver"
)

// cloudLine loads the line of the session, verifies its cloud switch is on (57 if paused), and
// checks that the identity holds an active entitlement (53 if expired, frozen, unpaid, or its
// enterprise organization is inactive/expired). It caches the rights snapshot on the call so both
// feature-locked lookups and trailing response attachment reuse the same computation.
func (d *Dispatcher) cloudLine(c *call) (*models.App, *services.TerminalRights, *termserver.Outcome) {
	app, err := services.LoadTerminalApp(d.opts.DB, c.req.Session.AppID)
	if err != nil {
		refused := internalError("cloud action could not load the line", err)
		return nil, nil, &refused
	}
	if !app.CloudEnabled {
		refused := reject(termv1.Status_STATUS_CLOUD_PAUSED)
		return nil, nil, &refused
	}
	identity, err := services.NewIdentityService(d.opts.DB).WithContext(c.ctx).Get(c.req.Session.AppID, c.req.Session.EndUserID)
	if errors.Is(err, services.ErrEndUserNotFound) {
		refused := reject(termv1.Status_STATUS_FEATURE_LOCKED)
		return nil, nil, &refused
	}
	if err != nil {
		refused := internalError("cloud action could not load the identity", err)
		return nil, nil, &refused
	}
	rights, err := services.NewLinePolicyService(d.opts.DB).TerminalRightsFor(app, identity, c.req.Now)
	if err != nil {
		refused := internalError("cloud action could not work out the rights", err)
		return nil, nil, &refused
	}
	if !cloudEntitled(rights) {
		refused := reject(termv1.Status_STATUS_FEATURE_LOCKED)
		return nil, nil, &refused
	}
	c.snapshot = termauth.Snapshot(rights)
	return app, rights, nil
}

// cloudEntitled reports whether rights admit cloud primitives: active time for enterprise and
// time-billed personal identities, or positive coin balance / standalone purchased features on
// coin-billed personal lines.
func cloudEntitled(rights *services.TerminalRights) bool {
	if rights == nil {
		return false
	}
	if !rights.Personal || rights.TimeBilled {
		return rights.TimeValid
	}
	return rights.CoinBalance > 0 || len(rights.FeatCodes) > 0
}

// featuresFrom checks whether an already-computed TerminalRights holds a feature code, indexing
// the set lazily so unlocked entries avoid allocating a lookup map.
func featuresFrom(rights *services.TerminalRights) services.FeatureCheck {
	var held map[string]bool
	return func(code string) (bool, error) {
		if held == nil {
			held = make(map[string]bool, len(rights.FeatCodes))
			for _, feature := range rights.FeatCodes {
				held[feature] = true
			}
		}
		return held[code], nil
	}
}

// cloudRefusal maps a refusal of the cloud store to its status; ok is false for an internal error.
func cloudRefusal(err error) (termv1.Status, bool) {
	switch {
	case errors.Is(err, services.ErrCloudKeyInvalid):
		return termv1.Status_STATUS_FRAME_MALFORMED, true
	case errors.Is(err, services.ErrCloudDataTooLarge):
		return termv1.Status_STATUS_DATA_SIZE_EXCEEDED, true
	case errors.Is(err, services.ErrCloudQuotaFull):
		return termv1.Status_STATUS_STORAGE_QUOTA_FULL, true
	case errors.Is(err, services.ErrCloudKeyReserved):
		return termv1.Status_STATUS_KEY_RESERVED, true
	case errors.Is(err, services.ErrCloudFeatureLocked):
		return termv1.Status_STATUS_FEATURE_LOCKED, true
	}
	return 0, false
}

func cloudOutcome(err error, message string) termserver.Outcome {
	if status, ok := cloudRefusal(err); ok {
		return reject(status)
	}
	return internalError(message, err)
}

func (d *Dispatcher) cloud(c *call) *services.CloudPrimitiveService {
	return services.NewCloudPrimitiveService(d.opts.DB).WithContext(c.ctx)
}

// varFetch reads the cloud variables in effect for the identity.
func (d *Dispatcher) varFetch(c *call) termserver.Outcome {
	app, rights, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	values, err := d.cloud(c).FetchVars(app.AppID, c.req.Session.EndUserID, c.plain.GetVarFetch().GetKeys(), featuresFrom(rights))
	if err != nil {
		return cloudOutcome(err, "daily action could not read cloud variables")
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_VarFetch{VarFetch: &termv1.VarFetchResp{Values: values}}})
}

// varStore writes a user key of the identity.
func (d *Dispatcher) varStore(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	request := c.plain.GetVarStore()
	if err := d.cloud(c).StoreVar(app.AppID, c.req.Session.EndUserID, request.GetKey(), request.GetValue(), c.req.Now); err != nil {
		return cloudOutcome(err, "daily action could not store a cloud variable")
	}
	return result(&termv1.DailyResult{})
}

// varDelete removes a user key of the identity; a key that is not there is no error.
func (d *Dispatcher) varDelete(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	if err := d.cloud(c).DeleteVar(app.AppID, c.req.Session.EndUserID, c.plain.GetVarDelete().GetKey()); err != nil {
		return cloudOutcome(err, "daily action could not delete a cloud variable")
	}
	return result(&termv1.DailyResult{})
}

// linkFetch reads one hosted link of the line.
func (d *Dispatcher) linkFetch(c *call) termserver.Outcome {
	app, rights, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	url, err := d.cloud(c).FetchLink(app.AppID, c.plain.GetLinkFetch().GetKey(), featuresFrom(rights))
	if err != nil {
		return cloudOutcome(err, "daily action could not read a hosted link")
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_LinkFetch{LinkFetch: &termv1.LinkFetchResp{Url: url}}})
}

// credStore replaces one entry of the identity's vault; empty fields remove it.
func (d *Dispatcher) credStore(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	request := c.plain.GetCredStore()
	if err := d.cloud(c).StoreCred(app.AppID, c.req.Session.EndUserID, request.GetKey(), request.GetFields(), c.req.Now); err != nil {
		return cloudOutcome(err, "daily action could not store a vault entry")
	}
	return result(&termv1.DailyResult{})
}

// credFetch reads one entry of the identity's vault.
func (d *Dispatcher) credFetch(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	fields, err := d.cloud(c).FetchCred(app.AppID, c.req.Session.EndUserID, c.plain.GetCredFetch().GetKey())
	if err != nil {
		return cloudOutcome(err, "daily action could not read a vault entry")
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_CredFetch{CredFetch: &termv1.CredFetchResp{Fields: fields}}})
}

// telemetry takes a batch of events in and answers how many it accepted.
func (d *Dispatcher) telemetry(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	reported := c.plain.GetTelemetry().GetEvents()
	events := make([]services.TelemetryInput, 0, len(reported))
	for _, event := range reported {
		var occurred time.Time
		if at := event.GetOccurredAt(); at > 0 {
			occurred = time.UnixMilli(int64(at)) // #nosec G115 -- a time past 2262 is clamped to now anyway
		}
		events = append(events, services.TelemetryInput{
			EventType: event.GetEventType(), FeatCode: event.GetFeatCode(), OccurredAt: occurred, Extra: event.GetExtra(),
		})
	}
	accepted := services.NewTelemetryService(d.opts.DB).WithContext(c.ctx).Ingest(app.AppID, c.req.Session.EndUserID, events, c.req.Now)
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_Telemetry{Telemetry: &termv1.TelemetryResp{Accepted: uint32(accepted)}}}) // #nosec G115 -- at most one batch
}

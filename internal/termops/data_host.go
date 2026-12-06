package termops

import (
	"errors"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
)

// dataHostRetry is how long a client waits before asking again when the transfers are full.
const dataHostRetry = 10 * time.Second

func (d *Dispatcher) dataHost(c *call) *services.DataHostService {
	return services.NewDataHostService(d.opts.DB).WithContext(c.ctx)
}

// dataHostOutcome maps a refusal of data hosting to its status: a line taking no uploads and a key
// the identity does not keep both answer 50; the transfers being full, or the instance having
// stopped data hosting, 65 with a time to retry.
func dataHostOutcome(c *call, err error, message string) termserver.Outcome {
	switch {
	case errors.Is(err, services.ErrDataHostOff), errors.Is(err, services.ErrDataHostNotFound):
		return reject(termv1.Status_STATUS_RESOURCE_NOT_FOUND)
	case errors.Is(err, services.ErrDataHostBusy), errors.Is(err, services.ErrDataHostStopped):
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, c.req.Now.Add(dataHostRetry))
	}
	return cloudOutcome(err, message)
}

// dataPresign signs an address to upload or download one of the identity's hosted files.
func (d *Dispatcher) dataPresign(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	request := c.plain.GetDataPresign()
	size := request.GetSizeBytes()
	if size > 1<<62 {
		return reject(termv1.Status_STATUS_DATA_SIZE_EXCEEDED)
	}
	address, err := d.dataHost(c).PresignForSession(app.AppID, c.req.Session.EndUserID, c.req.Session.SessionID, request.GetKey(), request.GetUpload(), int64(size), c.req.Now) // #nosec G115 -- bounded above
	if err != nil {
		return dataHostOutcome(c, err, "daily action could not sign a transfer address")
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_DataPresign{DataPresign: &termv1.DataPresignResp{
		Url: address.URL, ExpiresAt: termserver.UnixMilli(address.ExpiresAt),
	}}})
}

// dataList reads the identity's hosted files with its usage and quota.
func (d *Dispatcher) dataList(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	listing, err := d.dataHost(c).List(app.AppID, c.req.Session.EndUserID)
	if err != nil {
		return dataHostOutcome(c, err, "daily action could not list hosted files")
	}
	objects := make([]*termv1.DataObject, 0, len(listing.Objects))
	for _, object := range listing.Objects {
		objects = append(objects, &termv1.DataObject{
			Key: object.Key, SizeBytes: uint64(object.SizeBytes), UploadedAt: termserver.UnixMilli(object.UploadedAt), // #nosec G115 -- sizes are never negative
		})
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_DataList{DataList: &termv1.DataListResp{
		Objects: objects, UsedBytes: uint64(listing.UsedBytes), QuotaBytes: uint64(listing.QuotaBytes), // #nosec G115 -- never negative
		MaxFileBytes: uint64(listing.MaxFileBytes), MaxObjects: uint32(listing.MaxObjects), // #nosec G115 -- bounded by configuration
	}}})
}

// dataDelete removes one hosted file of the identity.
func (d *Dispatcher) dataDelete(c *call) termserver.Outcome {
	app, _, refused := d.cloudLine(c)
	if refused != nil {
		return *refused
	}
	if err := d.dataHost(c).Delete(app.AppID, c.req.Session.EndUserID, c.plain.GetDataDelete().GetKey()); err != nil {
		return dataHostOutcome(c, err, "daily action could not delete a hosted file")
	}
	return result(&termv1.DailyResult{})
}

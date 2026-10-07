package termsession

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
)

var t0 = time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

func testSession(id, user, chain string, created time.Time) Session {
	return Session{
		SessionID: id, AppID: "line-1", EndUserID: user, VersionID: "v1", ChainID: chain,
		SessionKey: []byte("session-key"), SignKey: []byte("sign-key"),
		CreatedAt: created, LastSeenAt: created, ExpiresAt: created.Add(6 * time.Minute), HardExpiresAt: created.Add(time.Hour),
	}
}

func mustCreate(t *testing.T, store *MemoryStore, s Session, quota int) []Session {
	t.Helper()
	displaced, err := store.Create(s, quota, s.CreatedAt)
	if err != nil {
		t.Fatal(err)
	}
	return displaced
}

func requireEnded(t *testing.T, store *MemoryStore, id string, now time.Time, reason EndReason) {
	t.Helper()
	_, err := store.Get(id, now)
	var ended *EndedError
	if !errors.As(err, &ended) || ended.Reason != reason {
		t.Fatalf("session %s: got %v, want ended %s", id, err, reason)
	}
}

func TestGetTouchAndExpiry(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("s1", "u1", "c1", t0), 0)

	got, err := store.Get("s1", t0.Add(time.Minute))
	if err != nil || string(got.SignKey) != "sign-key" {
		t.Fatalf("get: %v", err)
	}
	got.SignKey[0] = 'X'
	if again, _ := store.Get("s1", t0); string(again.SignKey) != "sign-key" {
		t.Fatal("callers can change the stored keys through a returned copy")
	}

	touched, err := store.Touch("s1", t0.Add(5*time.Minute), 6*time.Minute)
	if err != nil || !touched.ExpiresAt.Equal(t0.Add(11*time.Minute)) || !touched.LastSeenAt.Equal(t0.Add(5*time.Minute)) {
		t.Fatalf("touch: %+v %v", touched, err)
	}
	capped, err := store.Touch("s1", t0.Add(10*time.Minute), 2*time.Hour)
	if err != nil || !capped.ExpiresAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("a heartbeat pushed past the hard expiry: %+v %v", capped, err)
	}
	if _, err := store.Get("s1", t0.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("at the hard expiry: %v", err)
	}
	if _, err := store.Touch("s1", t0.Add(time.Hour), time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("touch after expiry: %v", err)
	}
}

func TestCreateRejectsDuplicatesAndIncompleteSessions(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("s1", "u1", "c1", t0), 0)
	if _, err := store.Create(testSession("s1", "u1", "c2", t0), 0, t0); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := store.Create(Session{SessionID: "s2"}, 0, t0); err == nil {
		t.Fatal("a session without an identity was stored")
	}
}

func TestSameChainReplacesItsSession(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("old", "u1", "c1", t0), 0)
	displaced := mustCreate(t, store, testSession("new", "u1", "c1", t0.Add(time.Minute)), 0)
	if len(displaced) != 1 || displaced[0].SessionID != "old" {
		t.Fatalf("displaced %+v", displaced)
	}
	if _, err := store.Get("old", t0.Add(2*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a rebuilt session must read as gone, not kicked: %v", err)
	}
}

func TestQuotaKicksTheOldestSession(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("a", "u1", "c1", t0), 2)
	mustCreate(t, store, testSession("b", "u1", "c2", t0.Add(time.Minute)), 2)
	mustCreate(t, store, testSession("other", "u2", "c9", t0.Add(time.Minute)), 2)
	displaced := mustCreate(t, store, testSession("c", "u1", "c3", t0.Add(2*time.Minute)), 2)
	if len(displaced) != 1 || displaced[0].SessionID != "a" {
		t.Fatalf("displaced %+v", displaced)
	}
	requireEnded(t, store, "a", t0.Add(3*time.Minute), EndKicked)
	if _, err := store.Get("other", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("another identity was touched: %v", err)
	}
	// The end record lasts until the kicked session would have expired, then it is just gone.
	if _, err := store.Get("a", t0.Add(6*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after its expiry: %v", err)
	}

	mustCreate(t, store, testSession("solo", "u3", "c7", t0), 1)
	mustCreate(t, store, testSession("solo2", "u3", "c8", t0.Add(time.Second)), 1)
	requireEnded(t, store, "solo", t0.Add(2*time.Second), EndKicked)
}

func TestEndRemoveAndList(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("s1", "u1", "c1", t0), 0)
	s2 := testSession("s2", "u2", "c2", t0)
	s2.VersionID = "v2"
	mustCreate(t, store, s2, 0)
	s3 := testSession("s3", "u3", "c3", t0)
	s3.AppID = "line-2"
	mustCreate(t, store, s3, 0)

	if n := len(store.List(Match{}, t0)); n != 3 {
		t.Fatalf("list all: %d", n)
	}
	if n := len(store.List(Match{AppIDs: []string{}}, t0)); n != 0 {
		t.Fatalf("an empty line list matched %d", n)
	}
	if n := len(store.List(Match{AppIDs: []string{"line-1"}}, t0)); n != 2 {
		t.Fatalf("list line-1: %d", n)
	}

	if n := store.End(Match{VersionID: "v2"}, EndRevoked, t0); n != 1 {
		t.Fatalf("end by version: %d", n)
	}
	requireEnded(t, store, "s2", t0.Add(time.Minute), EndRevoked)
	_, err := store.Get("s2", t0.Add(time.Minute))
	var ended *EndedError
	if !errors.As(err, &ended) || ended.AppID != "line-1" || ended.VersionID != "v2" {
		t.Fatalf("an ended session names its line and version for the offer of a newer build: %v", err)
	}
	if !store.EndOne("s1", EndKicked, t0) || store.EndOne("s1", EndKicked, t0) {
		t.Fatal("EndOne must end a live session once")
	}
	requireEnded(t, store, "s1", t0.Add(time.Minute), EndKicked)

	if n := store.Remove(Match{AppIDs: []string{"line-2"}}); n != 1 {
		t.Fatalf("remove: %d", n)
	}
	if _, err := store.Get("s3", t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed session leaves a trace: %v", err)
	}
}

func TestNextSeqStartsAtOneAndStopsBelowTheLimit(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("s1", "u1", "c1", t0), 0)
	if seq, err := store.NextSeq("s1"); err != nil || seq != 1 {
		t.Fatalf("first seq %d %v", seq, err)
	}
	var wg sync.WaitGroup
	seen := sync.Map{}
	for range 50 {
		wg.Go(func() {
			seq, err := store.NextSeq("s1")
			if err != nil {
				t.Error(err)
				return
			}
			if _, dup := seen.LoadOrStore(seq, true); dup {
				t.Errorf("sequence %d handed out twice", seq)
			}
		})
	}
	wg.Wait()

	store.sessions["s1"].lastSeq = termcrypto.SeqLimit - 2
	if seq, err := store.NextSeq("s1"); err != nil || seq != termcrypto.SeqLimit-1 {
		t.Fatalf("last seq %d %v", seq, err)
	}
	if _, err := store.NextSeq("s1"); !errors.Is(err, termcrypto.ErrSeqExhausted) {
		t.Fatalf("past the limit: %v", err)
	}
	if _, err := store.NextSeq("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestSweepDropsExpiredSessionsAndEndRecords(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("s1", "u1", "c1", t0), 0)
	mustCreate(t, store, testSession("s2", "u2", "c2", t0.Add(10*time.Minute)), 0)
	store.EndOne("s2", EndKicked, t0.Add(10*time.Minute))
	if n := store.Sweep(t0.Add(7 * time.Minute)); n != 1 {
		t.Fatalf("swept %d", n)
	}
	if len(store.sessions) != 0 || len(store.byUser) != 0 || len(store.byChain) != 0 || len(store.ended) != 1 {
		t.Fatalf("indexes left behind: %d %d %d %d", len(store.sessions), len(store.byUser), len(store.byChain), len(store.ended))
	}
	store.Sweep(t0.Add(time.Hour))
	if len(store.ended) != 0 {
		t.Fatal("an expired end record was kept")
	}
}

func TestHintAndThrottleFlagsFollowTheIdentityOnItsLine(t *testing.T) {
	store := NewMemoryStore()
	mustCreate(t, store, testSession("s1", "u1", "c1", t0), 0)
	mustCreate(t, store, testSession("s2", "u1", "c2", t0), 0)
	other := testSession("s3", "u1", "c3", t0)
	other.AppID = "line-2"
	mustCreate(t, store, other, 0)

	if n := store.SetThrottled("line-1", "u1", true); n != 2 {
		t.Fatalf("throttled %d sessions, want the two on line-1", n)
	}
	if n := store.SetHint("line-1", "u1", true); n != 2 {
		t.Fatalf("hinted %d sessions", n)
	}
	for _, id := range []string{"s1", "s2"} {
		session, err := store.Get(id, t0)
		if err != nil || !session.Throttled || !session.Hint {
			t.Fatalf("%s: throttled %v hint %v err %v", id, session.Throttled, session.Hint, err)
		}
	}
	if session, _ := store.Get("s3", t0); session.Throttled || session.Hint {
		t.Fatal("a session on another line was flagged")
	}
	store.SetThrottled("line-1", "u1", false)
	if session, _ := store.Get("s1", t0); session.Throttled || !session.Hint {
		t.Fatal("clearing the throttle flag must leave the hint alone")
	}
}

func seated(id, chain string, created time.Time) Session {
	session := testSession(id, "shared-"+id, chain, created)
	session.OrganizationID = "org-1"
	return session
}

func TestSeatedSessionsCountByChainAndNeverPastTheCap(t *testing.T) {
	store := NewMemoryStore()
	if _, err := store.CreateSeated(seated("s1", "c1", t0), 2, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateSeated(seated("s2", "c2", t0), 2, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateSeated(seated("s3", "c3", t0), 2, t0); !errors.Is(err, ErrSeatPoolFull) {
		t.Fatalf("a third machine took a seat: %v", err)
	}
	if _, err := store.Get("s3", t0); !errors.Is(err, ErrNotFound) {
		t.Fatal("a refused session was stored")
	}
	// The same chain coming back replaces its own session instead of taking another seat.
	displaced, err := store.CreateSeated(seated("s1b", "c1", t0.Add(time.Minute)), 2, t0.Add(time.Minute))
	if err != nil || len(displaced) != 1 || displaced[0].SessionID != "s1" {
		t.Fatalf("same chain: displaced %v, err %v", displaced, err)
	}
	// Another organization has seats of its own.
	other := seated("x1", "cx", t0)
	other.OrganizationID = "org-2"
	if _, err := store.CreateSeated(other, 1, t0); err != nil {
		t.Fatal(err)
	}
	// A session that ended or ran out hands its seat back.
	store.EndOne("s2", EndLoggedOut, t0.Add(time.Minute))
	if _, err := store.CreateSeated(seated("s3", "c3", t0.Add(time.Minute)), 2, t0.Add(time.Minute)); err != nil {
		t.Fatalf("an ended session kept its seat: %v", err)
	}
	if n := store.End(Match{OrganizationID: "org-1"}, EndSeatRevoked, t0.Add(time.Minute)); n != 2 {
		t.Fatalf("ending the organization ended %d sessions", n)
	}
	if len(store.byOrg["org-1"]) != 0 || len(store.byOrg["org-2"]) != 1 {
		t.Fatal("the organization index was not kept in step")
	}
	if _, err := store.CreateSeated(Session{SessionID: "bad", EndUserID: "u"}, 1, t0); err == nil {
		t.Fatal("a seated session needs an organization and a chain")
	}
}

func TestSetDefaultRestores(t *testing.T) {
	first := Default()
	replacement := NewMemoryStore()
	restore := SetDefault(replacement)
	if Default() != replacement {
		t.Fatal("SetDefault did not replace the store")
	}
	restore()
	if Default() != first {
		t.Fatal("restore did not put the previous store back")
	}
}

// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
)

// sampleSize is the most mails a preview shows.
const sampleSize = 10

var (
	errScanNeeded   = refuse(http.StatusConflict, gen.ProblemCodeScanNeeded, "Read the inbox again")
	errTrashUnknown = refuse(http.StatusConflict, gen.ProblemCodeTrashUnknown, "The server names no folder for the trash")
)

func toScan(s sqlcgen.GetScanRow) *gen.Scan {
	return &gen.Scan{
		State: gen.ScanState(s.State), ReadCount: int(s.ReadCount), TotalCount: int(s.TotalCount), StartedAt: s.CreatedAt,
		FinishedAt: s.FinishedAt, ErrorCode: s.ErrorCode,
	}
}

// finishedScan is the scan the overview of the mailbox shows.
func (a *api) finishedScan(ctx context.Context, q *sqlcgen.Queries, mailboxID uuid.UUID) (sqlcgen.GetScanRow, bool, error) {
	s, err := q.GetFinishedScan(ctx, sqlcgen.GetFinishedScanParams{UserID: a.user(ctx), MailboxID: mailboxID})
	if db.IsNoRows(err) {
		return sqlcgen.GetScanRow{}, false, nil
	}
	return sqlcgen.GetScanRow(s), err == nil, err
}

// GetScan implements gen.StrictServerInterface.
func (a *api) GetScan(ctx context.Context, r gen.GetScanRequestObject) (gen.GetScanResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	var out gen.GetScan200JSONResponse
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		finished, ok, err := a.finishedScan(ctx, q, box.ID)
		if err != nil {
			return err
		}
		if ok {
			out.Finished = toScan(finished)
		}
		open, err := q.GetOpenScan(ctx, sqlcgen.GetOpenScanParams{UserID: a.user(ctx), MailboxID: box.ID})
		if db.IsNoRows(err) {
			return nil
		}
		if err == nil {
			out.Current = toScan(sqlcgen.GetScanRow(open))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// StartScan implements gen.StrictServerInterface.
func (a *api) StartScan(ctx context.Context, r gen.StartScanRequestObject) (gen.StartScanResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	if box.State != "active" {
		return nil, refuse(http.StatusConflict, gen.ProblemCodeMailboxUnavailable, "Enter the password of the mailbox again")
	}
	user := a.user(ctx)
	var scan sqlcgen.GetScanRow
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		// Two clicks at once start one scan.
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		if err := q.DeleteFailedScans(ctx, sqlcgen.DeleteFailedScansParams{UserID: user, MailboxID: box.ID}); err != nil {
			return err
		}
		open, err := q.GetOpenScan(ctx, sqlcgen.GetOpenScanParams{UserID: user, MailboxID: box.ID})
		if !db.IsNoRows(err) {
			scan = sqlcgen.GetScanRow(open)
			return err
		}
		id, now := uuid.Must(uuid.NewV7()), a.s.Now()
		if err := q.InsertScan(ctx, sqlcgen.InsertScanParams{ID: id, UserID: user, MailboxID: box.ID, NextRunAt: now, CreatedAt: now}); err != nil {
			return err
		}
		scan, err = q.GetScan(ctx, sqlcgen.GetScanParams{UserID: user, ID: id})
		return err
	})
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Cleanup)
	return gen.StartScan202JSONResponse(*toScan(scan)), nil
}

// StopScan implements gen.StrictServerInterface.
func (a *api) StopScan(ctx context.Context, r gen.StopScanRequestObject) (gen.StopScanResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		_, err := q.DeleteRunningScan(ctx, sqlcgen.DeleteRunningScanParams{UserID: a.user(ctx), MailboxID: box.ID})
		return err
	}); err != nil {
		return nil, err
	}
	a.publish(ctx, events.Cleanup)
	return gen.StopScan204Response{}, nil
}

func senderCursor(total int64, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(total, 10) + "," + id.String()))
}

func parseSenderCursor(s string) (int64, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, uuid.Nil, errInvalid
	}
	total, text, ok := strings.Cut(string(raw), ",")
	n, errN := strconv.ParseInt(total, 10, 64)
	id, errID := uuid.Parse(text)
	if !ok || errN != nil || errID != nil {
		return 0, uuid.Nil, errInvalid
	}
	return n, id, nil
}

// ListSenders implements gen.StrictServerInterface.
func (a *api) ListSenders(ctx context.Context, r gen.ListSendersRequestObject) (gen.ListSendersResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	limit := defaultLimit
	if r.Params.Limit != nil {
		limit = *r.Params.Limit
	}
	if limit < 1 || limit > 100 {
		return nil, errInvalid
	}
	params := sqlcgen.ListSendersParams{
		UserID: a.user(ctx), BeforeTotal: 1<<62 - 1, BeforeID: uuid.Max, MaxRows: int32(limit) + 1, //nolint:gosec // At most 101.
	}
	if r.Params.Cursor != nil {
		if params.BeforeTotal, params.BeforeID, err = parseSenderCursor(*r.Params.Cursor); err != nil {
			return nil, err
		}
	}
	var rows []sqlcgen.ListSendersRow
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		scan, ok, err := a.finishedScan(ctx, q, box.ID)
		if err != nil || !ok {
			return err
		}
		params.ScanID = scan.ID
		rows, err = q.ListSenders(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	out := gen.ListSenders200JSONResponse{Items: []gen.Sender{}}
	if len(rows) > limit {
		rows = rows[:limit]
		next := senderCursor(rows[limit-1].Total, rows[limit-1].ID)
		out.NextCursor = &next
	}
	for _, s := range rows {
		out.Items = append(out.Items, gen.Sender{
			Id: s.ID, SenderName: s.SenderName, SenderAddress: s.SenderAddress, Total: int(s.Total), Unread: int(s.Unread),
			Oldest: s.Oldest, Newest: s.Newest, Unsubscribable: s.Unsubscribable,
		})
	}
	return out, nil
}

// inboxAt signs in, opens the inbox read-only and checks that its UIDs are still those of a scan.
func (a *api) inboxAt(ctx context.Context, box sqlcgen.Mailbox, validity int64) (*mailbox.Session, error) {
	session, err := a.live(ctx, box)
	if err != nil {
		return nil, err
	}
	inbox, err := session.SelectInbox(true)
	if err != nil {
		session.Close()
		return nil, mailError(err)
	}
	if int64(inbox.UIDValidity) != validity {
		session.Close()
		return nil, errScanNeeded
	}
	return session, nil
}

// GetUnsubscribe implements gen.StrictServerInterface. The addresses often hold a token of the
// reader, so they are read when asked for and stored nowhere.
func (a *api) GetUnsubscribe(ctx context.Context, r gen.GetUnsubscribeRequestObject) (gen.GetUnsubscribeResponseObject, error) {
	var sender sqlcgen.GetScanSenderRow
	var uid int64
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		if sender, err = q.GetScanSender(ctx, sqlcgen.GetScanSenderParams{UserID: a.user(ctx), ID: r.SenderId}); err != nil {
			return err
		}
		uid, err = q.GetUnsubscribableUID(ctx, sqlcgen.GetUnsubscribableUIDParams{
			UserID: a.user(ctx), ScanID: sender.ScanID, SenderAddress: sender.SenderAddress,
		})
		return err
	})
	if err != nil {
		return nil, found(err)
	}
	box, err := a.mailbox(ctx, sender.MailboxID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, err := a.inboxAt(ctx, box, sender.UidValidity)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	headers, err := session.Headers([]uint32{uint32(uid)}) //nolint:gosec // A UID has 32 bits.
	if err != nil {
		return nil, mailError(err)
	}
	if len(headers) != 1 {
		return nil, mailError(mailbox.ErrGone)
	}
	return gen.GetUnsubscribe200JSONResponse{
		WebUrl: optional(headers[0].UnsubscribeWeb), MailUrl: optional(headers[0].UnsubscribeMail),
	}, nil
}

func toCleanup(c sqlcgen.GetCleanupRow) gen.Cleanup {
	out := gen.Cleanup{
		Id: c.ID, Kind: gen.CleanupKind(c.Kind), TargetFolder: c.TargetFolder, SenderAddress: c.SenderAddress,
		State: gen.CleanupState(c.State), TotalCount: int(c.TotalCount), ProcessedCount: int(c.ProcessedCount),
		SkippedCount: int(c.SkippedCount), CreatedAt: c.CreatedAt, FinishedAt: c.FinishedAt, ErrorCode: c.ErrorCode,
	}
	if c.OlderThan.Valid {
		out.OlderThan = &openapi_types.Date{Time: c.OlderThan.Time}
	}
	return out
}

// checkCleanup checks what a person asked to clean up.
func checkCleanup(b *gen.CleanupCreate) error {
	switch b.Kind {
	case gen.CleanupKindArchive, gen.CleanupKindMarkRead, gen.CleanupKindDelete:
		if b.TargetFolder != nil && *b.TargetFolder != "" {
			return invalid("Only move takes a folder.")
		}
	case gen.CleanupKindMove:
		if f := b.TargetFolder; f == nil || *f == "" || len([]rune(*f)) > 500 || strings.EqualFold(*f, "INBOX") {
			return invalid("Move needs a folder.")
		}
	default:
		return invalid("The action is not one of the list.")
	}
	if b.SenderId == nil && b.OlderThan == nil {
		return invalid("Choose a sender, a date or both.")
	}
	if d := b.OlderThan; d != nil && (d.Year() < 2000 || d.Year() > 9999) {
		return errInvalid
	}
	return nil
}

// target is the folder the mails of a cleanup go to, nil when they stay.
func target(kind gen.CleanupKind, chosen *string, box sqlcgen.Mailbox, session *mailbox.Session) (*string, error) {
	if kind == gen.CleanupKindMarkRead {
		return nil, nil
	}
	if !session.MoveSupported() {
		return nil, mailError(mailbox.ErrMoveMissing)
	}
	switch kind { //nolint:exhaustive // mark_read returned above, move is below.
	case gen.CleanupKindArchive:
		if box.ArchiveFolder == nil {
			return nil, refuse(http.StatusConflict, gen.ProblemCodeArchiveUnknown, "Choose an archive folder first")
		}
		return box.ArchiveFolder, nil
	case gen.CleanupKindDelete:
		folders, err := session.Folders()
		if err != nil {
			return nil, mailError(err)
		}
		i := slices.IndexFunc(folders, func(f mailbox.Folder) bool { return f.Trash })
		if i < 0 {
			return nil, errTrashUnknown
		}
		return &folders[i].Name, nil
	}
	return chosen, nil
}

// selected is which mails of the finished scan a cleanup is about.
type selected struct {
	params   sqlcgen.SelectScanUIDsParams
	validity int64
	uids     []int64
}

// selectMails picks the mails of the finished scan. It does not ask the server.
func (a *api) selectMails(ctx context.Context, mailboxID uuid.UUID, b *gen.CleanupCreate) (selected, error) {
	out := selected{params: sqlcgen.SelectScanUIDsParams{UserID: a.user(ctx)}}
	if b.OlderThan != nil {
		from, _, err := a.span(ctx, *b.OlderThan)
		if err != nil {
			return out, err
		}
		out.params.Before = &from
	}
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		scan, ok, err := a.finishedScan(ctx, q, mailboxID)
		if err != nil {
			return err
		}
		if !ok {
			return errScanNeeded
		}
		out.params.ScanID, out.validity = scan.ID, scan.UidValidity
		if b.SenderId != nil {
			sender, err := q.GetScanSender(ctx, sqlcgen.GetScanSenderParams{UserID: a.user(ctx), ID: *b.SenderId})
			if err != nil {
				return found(err)
			}
			if sender.ScanID != scan.ID {
				return errNotFound
			}
			out.params.SenderAddress = &sender.SenderAddress
		}
		out.uids, err = q.SelectScanUIDs(ctx, out.params)
		return err
	})
	if err == nil && len(out.uids) == 0 {
		err = errScanNeeded
	}
	return out, err
}

// sample reads the newest of the mails, which are in the order of their arrival.
func sample(session *mailbox.Session, uids []int64) ([]gen.CleanupSample, error) {
	newest := make([]uint32, 0, sampleSize)
	for _, u := range uids[max(0, len(uids)-sampleSize):] {
		newest = append(newest, uint32(u)) //nolint:gosec // A UID has 32 bits.
	}
	headers, err := session.Headers(newest)
	if err != nil {
		return nil, mailError(err)
	}
	slices.SortFunc(headers, func(x, y mailbox.Header) int { return y.ReceivedAt.Compare(x.ReceivedAt) })
	out := []gen.CleanupSample{}
	for _, h := range headers {
		out = append(out, gen.CleanupSample{
			SenderName: h.SenderName, SenderAddress: h.SenderAddress, Subject: h.Subject, ReceivedAt: h.ReceivedAt,
		})
	}
	return out, nil
}

// CreateCleanup implements gen.StrictServerInterface. It changes nothing in the mailbox: it counts
// the mails and fixes their UIDs, which a click then acts on.
func (a *api) CreateCleanup(ctx context.Context, r gen.CreateCleanupRequestObject) (gen.CreateCleanupResponseObject, error) {
	b := r.Body
	if err := checkCleanup(b); err != nil {
		return nil, err
	}
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	mails, err := a.selectMails(ctx, box.ID, b)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, err := a.inboxAt(ctx, box, mails.validity)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	folder, err := target(b.Kind, b.TargetFolder, box, session)
	if err != nil {
		return nil, err
	}
	seen, err := session.Seen()
	if err != nil {
		return nil, mailError(err)
	}
	uids := slices.DeleteFunc(mails.uids, func(u int64) bool {
		read, there := seen[uint32(u)] //nolint:gosec // A UID has 32 bits.
		return !there || (read && b.Kind == gen.CleanupKindMarkRead)
	})
	if len(uids) == 0 {
		return nil, errScanNeeded
	}
	shown, err := sample(session, uids)
	if err != nil {
		return nil, err
	}

	user, id := a.user(ctx), uuid.Must(uuid.NewV7())
	params := sqlcgen.InsertCleanupParams{
		ID: id, UserID: user, MailboxID: box.ID, Kind: string(b.Kind), TargetFolder: folder, SenderAddress: mails.params.SenderAddress,
		UidValidity: mails.validity, Uids: uids, TotalCount: int32(len(uids)), CreatedAt: a.s.Now(), //nolint:gosec // At most the UIDs of one search.
	}
	if b.OlderThan != nil {
		params.OlderThan = pgtype.Date{Time: time.Date(b.OlderThan.Year(), b.OlderThan.Month(), b.OlderThan.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	}
	var stored sqlcgen.GetCleanupRow
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.DeletePreviews(ctx, sqlcgen.DeletePreviewsParams{UserID: user, MailboxID: box.ID}); err != nil {
			return err
		}
		if err := q.InsertCleanup(ctx, params); err != nil {
			return err
		}
		stored, err = q.GetCleanup(ctx, sqlcgen.GetCleanupParams{UserID: user, ID: id})
		return err
	}); err != nil {
		return nil, err
	}
	out := toCleanup(stored)
	out.Sample = &shown
	return gen.CreateCleanup201JSONResponse(out), nil
}

// ListCleanups implements gen.StrictServerInterface.
func (a *api) ListCleanups(ctx context.Context, r gen.ListCleanupsRequestObject) (gen.ListCleanupsResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	out := gen.ListCleanups200JSONResponse{Items: []gen.Cleanup{}}
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		rows, err := q.ListCleanups(ctx, sqlcgen.ListCleanupsParams{UserID: a.user(ctx), MailboxID: box.ID})
		for _, c := range rows {
			out.Items = append(out.Items, toCleanup(sqlcgen.GetCleanupRow(c)))
		}
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// change applies a click to a cleanup and returns it. A cleanup the click does not fit stays.
func (a *api) change(ctx context.Context, id uuid.UUID, apply func(q *sqlcgen.Queries, now time.Time) (int64, error)) (gen.Cleanup, error) {
	var stored sqlcgen.GetCleanupRow
	var changed int64
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		if changed, err = apply(q, a.s.Now()); err != nil {
			return err
		}
		stored, err = q.GetCleanup(ctx, sqlcgen.GetCleanupParams{UserID: a.user(ctx), ID: id})
		return err
	})
	if err != nil {
		return gen.Cleanup{}, found(err)
	}
	if changed > 0 {
		a.publish(ctx, events.Cleanup)
	}
	return toCleanup(stored), nil
}

// ConfirmCleanup implements gen.StrictServerInterface.
func (a *api) ConfirmCleanup(ctx context.Context, r gen.ConfirmCleanupRequestObject) (gen.ConfirmCleanupResponseObject, error) {
	out, err := a.change(ctx, r.CleanupId, func(q *sqlcgen.Queries, now time.Time) (int64, error) {
		return q.ConfirmCleanup(ctx, sqlcgen.ConfirmCleanupParams{UserID: a.user(ctx), ID: r.CleanupId, Now: now})
	})
	if err != nil {
		return nil, err
	}
	return gen.ConfirmCleanup200JSONResponse(out), nil
}

// StopCleanup implements gen.StrictServerInterface.
func (a *api) StopCleanup(ctx context.Context, r gen.StopCleanupRequestObject) (gen.StopCleanupResponseObject, error) {
	out, err := a.change(ctx, r.CleanupId, func(q *sqlcgen.Queries, now time.Time) (int64, error) {
		return q.StopCleanup(ctx, sqlcgen.StopCleanupParams{UserID: a.user(ctx), ID: r.CleanupId, Now: &now})
	})
	if err != nil {
		return nil, err
	}
	return gen.StopCleanup200JSONResponse(out), nil
}

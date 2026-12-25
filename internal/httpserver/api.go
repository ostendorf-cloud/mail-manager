// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
	"github.com/ostendorf-cloud/mail-manager/internal/worker"
)

const (
	maxMailboxes = 5
	// liveTimeout bounds what a request does at a mail server, below the write timeout.
	liveTimeout  = 25 * time.Second
	defaultLimit = 50
)

// api implements the operations of the contract.
type api struct{ s *server }

var _ gen.StrictServerInterface = (*api)(nil)

// problemError is an answer that ends an operation with a problem.
type problemError struct {
	status        int
	code          gen.ProblemCode
	title, detail string
}

func (e *problemError) Error() string { return string(e.code) }

func refuse(status int, code gen.ProblemCode, title string) error {
	return &problemError{status: status, code: code, title: title}
}

var (
	errNotFound = refuse(http.StatusNotFound, gen.ProblemCodeNotFound, "Not found")
	errInvalid  = refuse(http.StatusBadRequest, gen.ProblemCodeInvalidRequest, "The request is not valid")
)

func invalid(detail string) error {
	return &problemError{status: http.StatusBadRequest, code: gen.ProblemCodeInvalidRequest, title: "The request is not valid", detail: detail}
}

// mailError is the answer when the mail server does not do what a request needs.
func mailError(err error) error {
	code := gen.ProblemCode(mailbox.Code(err))
	switch {
	case errors.Is(err, mailbox.ErrGone), errors.Is(err, mailbox.ErrMoveMissing), errors.Is(err, mailbox.ErrNoDrafts):
		return refuse(http.StatusConflict, code, "The mailbox does not allow this")
	case errors.Is(err, mailbox.ErrHostNotAllowed), errors.Is(err, mailbox.ErrSignIn),
		errors.Is(err, mailbox.ErrTLS), errors.Is(err, mailbox.ErrInbox):
		return refuse(http.StatusUnprocessableEntity, code, "The mail server cannot be used")
	}
	return refuse(http.StatusBadGateway, code, "The mail server did not answer")
}

// found turns a missing row into 404. A row of another person is missing too.
func found(err error) error {
	if db.IsNoRows(err) {
		return errNotFound
	}
	return err
}

func (a *api) user(ctx context.Context) uuid.UUID { return userFrom(ctx).ID }

// tx runs fn in a transaction of the signed-in person.
func (a *api) tx(ctx context.Context, fn func(q *sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, a.s.Pool, a.user(ctx), fn)
}

func (a *api) publish(ctx context.Context, topic events.Topic) {
	if err := events.Publish(ctx, sqlcgen.New(a.s.Pool), a.user(ctx), topic); err != nil {
		loggerFrom(ctx).WarnContext(ctx, "announcing a change failed", "error", err)
	}
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (a *api) me(ctx context.Context) (gen.Me, error) {
	u, err := sqlcgen.New(a.s.Pool).GetUser(ctx, a.user(ctx))
	if err != nil {
		return gen.Me{}, found(err)
	}
	me := gen.Me{
		Id: u.ID, Email: u.Email, Name: u.Name, Locale: gen.Locale(u.Locale), TimeZone: u.TimeZone,
		ModelConfigured: a.s.Triage != nil,
	}
	if a.s.Push != nil {
		me.PushPublicKey = optional(a.s.Push.PublicKey())
	}
	return me, nil
}

// GetMe implements gen.StrictServerInterface.
func (a *api) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	me, err := a.me(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(me), nil
}

func validZone(name string) bool {
	if name == "" || name == "Local" || len(name) > 64 {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// UpdateMe implements gen.StrictServerInterface.
func (a *api) UpdateMe(ctx context.Context, r gen.UpdateMeRequestObject) (gen.UpdateMeResponseObject, error) {
	me, err := a.me(ctx)
	if err != nil {
		return nil, err
	}
	if l := r.Body.Locale; l != nil {
		if *l != gen.EnUS && *l != gen.DeDE {
			return nil, invalid("The language is not one of the list.")
		}
		me.Locale = *l
	}
	if z := r.Body.TimeZone; z != nil {
		if !validZone(*z) {
			return nil, invalid("The time zone is not known.")
		}
		me.TimeZone = *z
	}
	if _, err := sqlcgen.New(a.s.Pool).UpdateUserSettings(ctx, sqlcgen.UpdateUserSettingsParams{
		ID: a.user(ctx), Locale: string(me.Locale), TimeZone: me.TimeZone,
	}); err != nil {
		return nil, err
	}
	return gen.UpdateMe200JSONResponse(me), nil
}

// DeleteMe implements gen.StrictServerInterface. The mailboxes, messages, actions and sessions go
// with the account.
func (a *api) DeleteMe(ctx context.Context, _ gen.DeleteMeRequestObject) (gen.DeleteMeResponseObject, error) {
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error { return q.DeleteUser(ctx, a.user(ctx)) }); err != nil {
		return nil, err
	}
	return gen.DeleteMe204Response{}, nil
}

// senderAddress is the From of a draft: the stored one, else the sign-in name when it is an address.
func senderAddress(m sqlcgen.Mailbox) string {
	if m.SenderAddress != nil {
		return *m.SenderAddress
	}
	if mailbox.ValidAddress(m.Username) {
		return m.Username
	}
	return ""
}

func toMailbox(m sqlcgen.Mailbox) gen.Mailbox {
	return gen.Mailbox{
		Id: m.ID, Name: m.Name, Host: m.Host, Port: int(m.Port), Security: gen.Security(m.Security),
		Username: m.Username, State: gen.MailboxState(m.State), ArchiveFolder: m.ArchiveFolder,
		ProposalFolders: append([]string{}, m.ProposalFolders...), MoveSupported: m.MoveSupported,
		LastSyncedAt: m.LastSyncedAt, ErrorCode: m.ErrorCode,
		DraftsFolder: m.DraftsFolder, SenderAddress: optional(senderAddress(m)),
	}
}

func (a *api) mailboxes(ctx context.Context) ([]gen.Mailbox, error) {
	out := []gen.Mailbox{}
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		rows, err := q.ListMailboxes(ctx, a.user(ctx))
		for _, m := range rows {
			out = append(out, toMailbox(m))
		}
		return err
	})
	return out, err
}

// ListMailboxes implements gen.StrictServerInterface.
func (a *api) ListMailboxes(ctx context.Context, _ gen.ListMailboxesRequestObject) (gen.ListMailboxesResponseObject, error) {
	items, err := a.mailboxes(ctx)
	if err != nil {
		return nil, err
	}
	return gen.ListMailboxes200JSONResponse{Items: items}, nil
}

func (a *api) mailbox(ctx context.Context, id uuid.UUID) (sqlcgen.Mailbox, error) {
	var box sqlcgen.Mailbox
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		box, err = q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: a.user(ctx), ID: id})
		return err
	})
	return box, found(err)
}

// GetMailbox implements gen.StrictServerInterface.
func (a *api) GetMailbox(ctx context.Context, r gen.GetMailboxRequestObject) (gen.GetMailboxResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	return gen.GetMailbox200JSONResponse(toMailbox(box)), nil
}

// connectLimit counts a try to sign in with a password a person typed.
func (a *api) connectLimit(ctx context.Context) error {
	if ok, _ := a.s.limits.connect.Allow(a.user(ctx).String()); !ok {
		return refuse(http.StatusTooManyRequests, gen.ProblemCodeRateLimited, "Too many tries, wait some minutes")
	}
	return nil
}

// probed is what a successful sign-in with a new password found.
type probed struct {
	moves           bool
	archive, drafts *string
}

// probe signs in and opens the inbox, before anything is stored.
func (a *api) probe(ctx context.Context, l mailbox.Login) (probed, error) {
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, err := a.s.Dialer.Connect(ctx, l)
	if err != nil {
		return probed{}, mailError(err)
	}
	defer session.Close()
	if _, err := session.SelectInbox(true); err != nil {
		return probed{}, mailError(err)
	}
	out := probed{moves: session.MoveSupported()}
	folders, err := session.Folders()
	if err != nil {
		return probed{}, mailError(err)
	}
	out.archive, out.drafts = mailbox.Special(folders)
	return out, nil
}

func validHost(h string) bool {
	return h != "" && len(h) <= 253 && !strings.ContainsAny(h, "/\\@ \t\r\n[]%")
}

// CreateMailbox implements gen.StrictServerInterface.
func (a *api) CreateMailbox(ctx context.Context, r gen.CreateMailboxRequestObject) (gen.CreateMailboxResponseObject, error) {
	b := r.Body
	name, host, username := strings.TrimSpace(b.Name), strings.ToLower(strings.TrimSpace(b.Host)), strings.TrimSpace(b.Username)
	switch {
	case name == "" || len([]rune(name)) > 100:
		return nil, invalid("The name needs 1 to 100 characters.")
	case !validHost(host):
		return nil, invalid("The server is a host name or an address.")
	case username == "" || len([]rune(username)) > 320 || b.Password == "" || len(b.Password) > 1024:
		return nil, invalid("The sign-in name and the password are required.")
	case (b.Security != gen.Tls || b.Port != 993) && (b.Security != gen.Starttls || b.Port != 143):
		return nil, invalid("Use port 993 with TLS or port 143 with STARTTLS.")
	}
	user := a.user(ctx)
	full := refuse(http.StatusConflict, gen.ProblemCodeMailboxLimit, "A person has at most 5 mailboxes")
	var count int64
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		count, err = q.CountMailboxes(ctx, user)
		return err
	}); err != nil {
		return nil, err
	}
	if count >= maxMailboxes {
		return nil, full
	}
	if err := a.connectLimit(ctx); err != nil {
		return nil, err
	}
	password := secret.String(b.Password)
	p, err := a.probe(ctx, mailbox.Login{Host: host, Port: b.Port, Security: string(b.Security), Username: username, Password: password})
	if err != nil {
		return nil, err
	}
	id := uuid.Must(uuid.NewV7())
	sealed, keyID, err := a.s.Cipher.Seal(password, worker.Password(id))
	if err != nil {
		return nil, err
	}
	var box sqlcgen.Mailbox
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		// Again in the transaction of the insert: two requests can pass the count above.
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		n, err := q.CountMailboxes(ctx, user)
		if err != nil {
			return err
		}
		if n >= maxMailboxes {
			return full
		}
		if err := q.InsertMailbox(ctx, sqlcgen.InsertMailboxParams{
			ID: id, UserID: user, Name: name, Host: host, Port: int32(b.Port), Security: string(b.Security), //nolint:gosec // 143 or 993.
			Username: username, Password: sealed, KeyID: keyID, ArchiveFolder: p.archive, MoveSupported: p.moves, NextSyncAt: a.s.Now(),
			DraftsFolder: p.drafts,
		}); err != nil {
			return err
		}
		box, err = q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: user, ID: id})
		return err
	})
	if db.IsUniqueViolation(err) {
		return nil, refuse(http.StatusConflict, gen.ProblemCodeMailboxExists, "This mailbox is already connected")
	}
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Mailboxes)
	return gen.CreateMailbox201JSONResponse(toMailbox(box)), nil
}

// UpdateMailbox implements gen.StrictServerInterface.
func (a *api) UpdateMailbox(ctx context.Context, r gen.UpdateMailboxRequestObject) (gen.UpdateMailboxResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if b.Name != nil {
		box.Name = strings.TrimSpace(*b.Name)
		if box.Name == "" || len([]rune(box.Name)) > 100 {
			return nil, invalid("The name needs 1 to 100 characters.")
		}
	}
	if b.ArchiveFolder != nil {
		if len([]rune(*b.ArchiveFolder)) > 500 || strings.EqualFold(*b.ArchiveFolder, "INBOX") {
			return nil, invalid("The archive folder cannot be used.")
		}
		box.ArchiveFolder = optional(*b.ArchiveFolder)
	}
	if b.DraftsFolder != nil {
		if len([]rune(*b.DraftsFolder)) > 500 || strings.EqualFold(*b.DraftsFolder, "INBOX") {
			return nil, invalid("The drafts folder cannot be used.")
		}
		box.DraftsFolder = optional(*b.DraftsFolder)
	}
	if b.SenderAddress != nil {
		address := strings.TrimSpace(*b.SenderAddress)
		if address != "" && !mailbox.ValidAddress(address) {
			return nil, invalid("The sender address is a mail address without a name.")
		}
		box.SenderAddress = optional(address)
	}
	if b.ProposalFolders != nil {
		folders := []string{}
		for _, f := range *b.ProposalFolders {
			if f == "" || len([]rune(f)) > 500 || strings.EqualFold(f, "INBOX") {
				return nil, invalid("A folder cannot be used.")
			}
			if !slices.Contains(folders, f) {
				folders = append(folders, f)
			}
		}
		if len(folders) > 20 {
			return nil, invalid("At most 20 folders can be proposed.")
		}
		box.ProposalFolders = folders
	}
	var sealed []byte
	var keyID string
	if b.Password != nil {
		if *b.Password == "" || len(*b.Password) > 1024 {
			return nil, invalid("The password cannot be used.")
		}
		if err := a.connectLimit(ctx); err != nil {
			return nil, err
		}
		password := secret.String(*b.Password)
		if _, err := a.probe(ctx, mailbox.Login{Host: box.Host, Port: int(box.Port), Security: box.Security, Username: box.Username, Password: password}); err != nil {
			return nil, err
		}
		if sealed, keyID, err = a.s.Cipher.Seal(password, worker.Password(box.ID)); err != nil {
			return nil, err
		}
	}
	user := a.user(ctx)
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		if _, err := q.UpdateMailboxSettings(ctx, sqlcgen.UpdateMailboxSettingsParams{
			UserID: user, ID: box.ID, Name: box.Name, ArchiveFolder: box.ArchiveFolder, ProposalFolders: box.ProposalFolders,
			DraftsFolder: box.DraftsFolder, SenderAddress: box.SenderAddress,
		}); err != nil {
			return err
		}
		if sealed != nil {
			if _, err := q.UpdateMailboxPassword(ctx, sqlcgen.UpdateMailboxPasswordParams{
				UserID: user, ID: box.ID, Password: sealed, KeyID: keyID, NextSyncAt: a.s.Now(),
			}); err != nil {
				return err
			}
		}
		box, err = q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: user, ID: box.ID})
		return found(err)
	})
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Mailboxes)
	return gen.UpdateMailbox200JSONResponse(toMailbox(box)), nil
}

// DeleteMailbox implements gen.StrictServerInterface.
func (a *api) DeleteMailbox(ctx context.Context, r gen.DeleteMailboxRequestObject) (gen.DeleteMailboxResponseObject, error) {
	var n int64
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		n, err = q.DeleteMailbox(ctx, sqlcgen.DeleteMailboxParams{UserID: a.user(ctx), ID: r.MailboxId})
		if err != nil {
			return err
		}
		return q.EndEmptyHolds(ctx, a.user(ctx))
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errNotFound
	}
	a.publish(ctx, events.Mailboxes)
	a.publish(ctx, events.Messages)
	return gen.DeleteMailbox204Response{}, nil
}

// SyncMailbox implements gen.StrictServerInterface.
func (a *api) SyncMailbox(ctx context.Context, r gen.SyncMailboxRequestObject) (gen.SyncMailboxResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	if box.State != "active" {
		return nil, refuse(http.StatusConflict, gen.ProblemCodeMailboxUnavailable, "Enter the password of the mailbox again")
	}
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		_, err := q.SyncMailboxNow(ctx, sqlcgen.SyncMailboxNowParams{UserID: a.user(ctx), ID: box.ID, Now: a.s.Now()})
		return err
	}); err != nil {
		return nil, err
	}
	return gen.SyncMailbox202Response{}, nil
}

// live signs in to a stored mailbox for one request. A refused password stops the mailbox, as in
// the background.
func (a *api) live(ctx context.Context, box sqlcgen.Mailbox) (*mailbox.Session, error) {
	if box.State != "active" {
		return nil, refuse(http.StatusConflict, gen.ProblemCodeMailboxUnavailable, "Enter the password of the mailbox again")
	}
	password, err := a.s.Cipher.Open(box.Password, box.KeyID, worker.Password(box.ID))
	if err != nil {
		return nil, err
	}
	session, err := a.s.Dialer.Connect(ctx, mailbox.Login{
		Host: box.Host, Port: int(box.Port), Security: box.Security, Username: box.Username, Password: password,
	})
	if errors.Is(err, mailbox.ErrSignIn) {
		if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
			_, err := q.FailMailboxSignIn(ctx, sqlcgen.FailMailboxSignInParams{UserID: box.UserID, ID: box.ID, Password: box.Password})
			return err
		}); err != nil {
			return nil, err
		}
		a.publish(ctx, events.Mailboxes)
	}
	if err != nil {
		return nil, mailError(err)
	}
	return session, nil
}

// ListFolders implements gen.StrictServerInterface.
func (a *api) ListFolders(ctx context.Context, r gen.ListFoldersRequestObject) (gen.ListFoldersResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, err := a.live(ctx, box)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	folders, err := session.Folders()
	if err != nil {
		return nil, mailError(err)
	}
	out := gen.ListFolders200JSONResponse{Items: []gen.Folder{}, MoveSupported: session.MoveSupported()}
	for _, f := range folders {
		out.Items = append(out.Items, gen.Folder{Name: f.Name, Archive: f.Archive, Trash: f.Trash, Drafts: f.Drafts})
	}
	return out, nil
}

// span is the day of date in the time zone of the person.
func (a *api) span(ctx context.Context, date openapi_types.Date) (from, to time.Time, err error) {
	me, err := a.me(ctx)
	if err != nil {
		return from, to, err
	}
	zone, err := time.LoadLocation(me.TimeZone)
	if err != nil {
		zone = time.UTC
	}
	y, m, d := date.Date()
	if y < 2000 || y > 9999 {
		return from, to, errInvalid
	}
	from = time.Date(y, m, d, 0, 0, 0, 0, zone)
	return from, time.Date(y, m, d+1, 0, 0, 0, 0, zone), nil
}

// GetDay implements gen.StrictServerInterface.
func (a *api) GetDay(ctx context.Context, r gen.GetDayRequestObject) (gen.GetDayResponseObject, error) {
	from, to, err := a.span(ctx, r.Date)
	if err != nil {
		return nil, err
	}
	boxes, err := a.mailboxes(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetDay200JSONResponse{Date: r.Date, Lists: []gen.DayList{}, Mailboxes: boxes, Automatic: []gen.DayAutomatic{}}
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		counts, err := q.CountDay(ctx, sqlcgen.CountDayParams{UserID: a.user(ctx), FromTime: from, ToTime: to})
		if err != nil {
			return err
		}
		for _, c := range counts {
			n := int(c.Total)
			switch c.Category {
			case "needs_you":
				out.Counts.NeedsYou = n
			case "info":
				out.Counts.Info = n
			case "newsletter":
				out.Counts.Newsletter = n
			case "automated":
				out.Counts.Automated = n
			case "not_summarized":
				out.Counts.NotSummarized = n
			}
		}
		lists, err := q.CountDayLists(ctx, sqlcgen.CountDayListsParams{UserID: a.user(ctx), FromTime: from, ToTime: to})
		for _, l := range lists {
			out.Lists = append(out.Lists, gen.DayList{ListId: l.ListID, Count: int(l.Total), Unread: int(l.Unread), InInbox: int(l.InInbox), OpenProposals: int(l.OpenProposals)})
		}
		if err != nil {
			return err
		}
		automatic, err := q.CountDayAutomatic(ctx, sqlcgen.CountDayAutomaticParams{UserID: a.user(ctx), FromTime: from, ToTime: to})
		for _, r := range automatic {
			out.Automatic = append(out.Automatic, gen.DayAutomatic{RuleId: r.RuleID, Done: int(r.Done), Failed: int(r.Failed), Undoable: int(r.Undoable)})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func toMessage(r sqlcgen.GetMessageRow) gen.Message {
	m := gen.Message{
		Id: r.ID, MailboxId: r.MailboxID, SenderName: r.SenderName, SenderAddress: r.SenderAddress, Subject: r.Subject,
		ReceivedAt: r.ReceivedAt, Seen: r.Seen, InInbox: r.InInbox, State: gen.MessageState(r.State),
		Summary: optional(r.Summary), Model: optional(r.Model), ListId: optional(r.ListID), GithubReason: optional(r.GithubReason),
		RuleId: r.RuleID, Recipients: append([]string{}, r.Recipients...),
	}
	if r.GithubKind != "" {
		kind := gen.GitHubKind(r.GithubKind)
		m.GithubKind = &kind
	}
	owner, repository := rules.GitHub(r.ListID)
	m.GithubOwner, m.GithubRepository = optional(owner), optional(repository)
	if r.Category != nil {
		c := gen.Category(*r.Category)
		m.Category = &c
	}
	if r.ActionID != uuid.Nil {
		m.Action = &gen.Action{
			Id: r.ActionID, Kind: gen.ActionKind(r.ActionKind), TargetFolder: r.TargetFolder,
			ProposedBy: gen.ActionProposedBy(r.ProposedBy), State: gen.ActionState(r.ActionState), ErrorCode: r.ErrorCode,
			UndoErrorCode: r.UndoErrorCode, UndoState: (*gen.UndoState)(r.UndoState),
		}
		if r.Automatic {
			m.Action.Automatic = &r.Automatic
		}
		if r.AlsoMarkRead {
			m.Action.AlsoMarkRead = &r.AlsoMarkRead
		}
	}
	return m
}

func cursor(t time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(t.UnixMicro(), 10) + "," + id.String()))
}

func parseCursor(s string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, errInvalid
	}
	micros, text, ok := strings.Cut(string(raw), ",")
	n, errN := strconv.ParseInt(micros, 10, 64)
	id, errID := uuid.Parse(text)
	if !ok || errN != nil || errID != nil {
		return time.Time{}, uuid.Nil, errInvalid
	}
	return time.UnixMicro(n), id, nil
}

// ListMessages implements gen.StrictServerInterface.
func (a *api) ListMessages(ctx context.Context, r gen.ListMessagesRequestObject) (gen.ListMessagesResponseObject, error) {
	p := r.Params
	from, to, err := a.span(ctx, p.Date)
	if err != nil {
		return nil, err
	}
	limit := defaultLimit
	if p.Limit != nil {
		limit = *p.Limit
	}
	if limit < 1 || limit > 100 || (p.Category != nil && p.ListId != nil) {
		return nil, errInvalid
	}
	params := sqlcgen.ListMessagesParams{
		UserID: a.user(ctx), FromTime: from, ToTime: to, MailboxID: p.MailboxId, ListID: p.ListId,
		Category: (*string)(p.Category), BeforeTime: to, BeforeID: uuid.Max, MaxRows: int32(limit) + 1, //nolint:gosec // At most 101.
	}
	if by := p.AutomaticBy; by != nil {
		if *by == "deleted" {
			params.AutomaticDeleted = true
		} else {
			id, err := uuid.Parse(*by)
			if err != nil {
				return nil, errInvalid
			}
			params.AutomaticRule = &id
		}
	}
	if p.Cursor != nil {
		if params.BeforeTime, params.BeforeID, err = parseCursor(*p.Cursor); err != nil {
			return nil, err
		}
	}
	var rows []sqlcgen.ListMessagesRow
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		rows, err = q.ListMessages(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	out := gen.ListMessages200JSONResponse{Items: []gen.Message{}}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		next := cursor(last.ReceivedAt, last.ID)
		out.NextCursor = &next
	}
	for _, row := range rows {
		out.Items = append(out.Items, toMessage(sqlcgen.GetMessageRow{
			ID: row.ID, MailboxID: row.MailboxID, SenderName: row.SenderName, SenderAddress: row.SenderAddress,
			Subject: row.Subject, ReceivedAt: row.ReceivedAt, Seen: row.Seen, InInbox: row.InInbox, ListID: row.ListID,
			GithubReason: row.GithubReason, GithubKind: row.GithubKind, Recipients: row.Recipients, RuleID: row.RuleID, State: row.State, Category: row.Category, Summary: row.Summary, Model: row.Model,
			ActionID: row.ActionID, ActionKind: row.ActionKind, TargetFolder: row.TargetFolder, ProposedBy: row.ProposedBy,
			ActionState: row.ActionState, ErrorCode: row.ErrorCode, Automatic: row.Automatic, AlsoMarkRead: row.AlsoMarkRead,
			UndoState: row.UndoState, UndoErrorCode: row.UndoErrorCode,
		}))
	}
	return out, nil
}

func (a *api) message(ctx context.Context, id uuid.UUID) (sqlcgen.GetMessageRow, error) {
	var m sqlcgen.GetMessageRow
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		m, err = q.GetMessage(ctx, sqlcgen.GetMessageParams{UserID: a.user(ctx), ID: id})
		return err
	})
	return m, found(err)
}

// GetMessage implements gen.StrictServerInterface.
func (a *api) GetMessage(ctx context.Context, r gen.GetMessageRequestObject) (gen.GetMessageResponseObject, error) {
	m, err := a.message(ctx, r.MessageId)
	if err != nil {
		return nil, err
	}
	return gen.GetMessage200JSONResponse(toMessage(m)), nil
}

// stored is a message that is still in the inbox, with its mailbox.
func (a *api) stored(ctx context.Context, id uuid.UUID) (sqlcgen.GetMessageRow, sqlcgen.Mailbox, error) {
	m, err := a.message(ctx, id)
	if err != nil {
		return m, sqlcgen.Mailbox{}, err
	}
	box, err := a.mailbox(ctx, m.MailboxID)
	if err == nil && !m.InInbox {
		err = mailError(mailbox.ErrGone)
	}
	return m, box, err
}

// openMail signs in, opens the inbox read-only and checks that the mail of the message is still
// there. The caller closes the session.
func (a *api) openMail(ctx context.Context, m sqlcgen.GetMessageRow, box sqlcgen.Mailbox) (*mailbox.Session, uint32, error) {
	session, err := a.live(ctx, box)
	if err != nil {
		return nil, 0, err
	}
	uid := uint32(m.Uid) //nolint:gosec // A UID is 32 bits.
	inbox, err := session.SelectInbox(true)
	if err == nil && int64(inbox.UIDValidity) != m.UidValidity {
		err = mailbox.ErrGone
	}
	if err == nil {
		_, err = session.Verify(uid, m.MessageIDHash)
	}
	if err != nil {
		session.Close()
		return nil, 0, mailError(err)
	}
	return session, uid, nil
}

// GetMessageContent implements gen.StrictServerInterface. The text is read from the mailbox and
// stored nowhere. Every answer of the API says Cache-Control: no-store.
func (a *api) GetMessageContent(ctx context.Context, r gen.GetMessageContentRequestObject) (gen.GetMessageContentResponseObject, error) {
	m, box, err := a.stored(ctx, r.MessageId)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, uid, err := a.openMail(ctx, m, box)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	text, truncated, err := session.Text(uid)
	if err != nil {
		return nil, mailError(err)
	}
	return gen.GetMessageContent200JSONResponse{Text: text, Truncated: truncated}, nil
}

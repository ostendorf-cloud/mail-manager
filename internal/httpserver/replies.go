// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/ai"
	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

const (
	// modelTimeout bounds the wait for the turn and the answer of the model together.
	modelTimeout = ai.CallTimeout
	// maxDraftText is the most characters of the text of a draft.
	maxDraftText = 20000
)

var (
	errRecipient = refuse(http.StatusConflict, gen.ProblemCodeRecipientUnknown, "The mail has no address to reply to")
	errNoModel   = refuse(http.StatusServiceUnavailable, gen.ProblemCodeModelUnavailable, "The model did not answer")
)

// toAnswer is what a reply to a mail needs from the mailbox. The session is closed when it returns,
// so no connection waits for the model.
func (a *api) toAnswer(ctx context.Context, m sqlcgen.GetMessageRow, box sqlcgen.Mailbox) (mailbox.Original, string, error) {
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, uid, err := a.openMail(ctx, m, box)
	if err != nil {
		return mailbox.Original{}, "", err
	}
	defer session.Close()
	original, err := session.Original(uid)
	if err != nil {
		return mailbox.Original{}, "", mailError(err)
	}
	if original.Recipient.Address == "" {
		return mailbox.Original{}, "", errRecipient
	}
	text, _, err := session.Text(uid)
	if err != nil {
		return mailbox.Original{}, "", mailError(err)
	}
	return original, text, nil
}

// askModel asks for the text of a reply and counts how it ended.
func (a *api) askModel(ctx context.Context, mail triage.ReplyMail) (string, error) {
	limited, cancel := context.WithTimeout(ctx, modelTimeout)
	defer cancel()
	text, err := a.s.Triage.Reply(limited, mail)
	switch {
	case err == nil:
		a.s.Metrics.Reply(ctx, "ok")
		return text, nil
	case ctx.Err() != nil:
		// The person left.
		return "", ctx.Err()
	}
	loggerFrom(ctx).WarnContext(ctx, "the model gave no reply", "error", err)
	if errors.Is(err, ai.ErrAnswer) {
		a.s.Metrics.Reply(ctx, "unusable")
		return "", refuse(http.StatusBadGateway, gen.ProblemCodeModelUnusable, "The answer of the model cannot be used")
	}
	a.s.Metrics.Reply(ctx, "provider_error")
	return "", errNoModel
}

// ProposeReply implements gen.StrictServerInterface. Nothing of it is stored.
func (a *api) ProposeReply(ctx context.Context, r gen.ProposeReplyRequestObject) (gen.ProposeReplyResponseObject, error) {
	var note string
	if r.Body.Note != nil {
		note = *r.Body.Note
	}
	if utf8.RuneCountInString(note) > triage.MaxNote {
		return nil, invalid("The note has at most 1000 characters.")
	}
	if a.s.Triage == nil {
		return nil, errNoModel
	}
	if ok, _ := a.s.limits.reply.Allow(a.user(ctx).String()); !ok {
		return nil, refuse(http.StatusTooManyRequests, gen.ProblemCodeRateLimited, "Too many proposals, wait some minutes")
	}
	m, box, err := a.stored(ctx, r.MessageId)
	if err != nil {
		return nil, err
	}
	original, text, err := a.toAnswer(ctx, m, box)
	if err != nil {
		return nil, err
	}
	reply, err := a.askModel(ctx, triage.ReplyMail{
		SenderName: m.SenderName, SenderAddress: m.SenderAddress, Subject: m.Subject, Date: m.ReceivedAt, Text: text, Note: note,
	})
	if err != nil {
		return nil, err
	}
	return gen.ProposeReply200JSONResponse{
		Text: reply, RecipientName: optional(original.Recipient.Name), RecipientAddress: original.Recipient.Address,
		RecipientDiffers: original.RecipientDiffers(), Subject: mailbox.ReplySubject(original.Subject),
	}, nil
}

// saveDraft writes the draft of a reply to the mail of the message.
func (a *api) saveDraft(ctx context.Context, id uuid.UUID, text string, now time.Time) (string, error) {
	m, box, err := a.stored(ctx, id)
	if err != nil {
		return "", err
	}
	if box.DraftsFolder == nil {
		return "", refuse(http.StatusConflict, gen.ProblemCodeDraftsUnknown, "Choose a drafts folder first")
	}
	from := senderAddress(box)
	if from == "" {
		return "", refuse(http.StatusConflict, gen.ProblemCodeSenderUnknown, "Enter a sender address first")
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, uid, err := a.openMail(ctx, m, box)
	if err != nil {
		return "", err
	}
	defer session.Close()
	original, err := session.Original(uid)
	if err != nil {
		return "", mailError(err)
	}
	if original.Recipient.Address == "" {
		return "", errRecipient
	}
	raw, err := mailbox.BuildDraft(mailbox.Draft{From: from, Original: original, Text: text, Date: now})
	if err != nil {
		return "", err
	}
	if err := session.AppendDraft(*box.DraftsFolder, raw); err != nil {
		return "", mailError(err)
	}
	return *box.DraftsFolder, nil
}

// CreateDraft implements gen.StrictServerInterface.
func (a *api) CreateDraft(ctx context.Context, r gen.CreateDraftRequestObject) (gen.CreateDraftResponseObject, error) {
	text := r.Body.Text
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > maxDraftText {
		return nil, invalid("The text needs 1 to 20000 characters.")
	}
	folder, err := a.saveDraft(ctx, r.MessageId, text, a.s.Now())
	if err != nil {
		return nil, err
	}
	return gen.CreateDraft201JSONResponse{Folder: folder}, nil
}

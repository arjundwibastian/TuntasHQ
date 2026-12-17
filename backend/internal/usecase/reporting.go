package usecase

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"tuntashq/internal/domain"
)

const Inactivity = 10 * time.Minute
const problemPrompt = "Apa kendala IT yang Anda alami? Mohon jelaskan dalam satu pesan teks."
const locationPrompt = "Di mana lokasi kendalanya? Mohon sebutkan gedung dan ruangan dalam satu pesan teks."
const expirationNotice = "Sesi laporan dibatalkan karena tidak ada aktivitas selama 10 menit atau terjadi kendala sistem. Laporan belum dibuat. Kirim /report untuk memulai kembali."
const guide = "Kirim /report untuk memulai laporan atau /cancel untuk membatalkan laporan yang aktif. Kirim perintah tanpa tambahan teks."
const answerGuide = "Mohon kirim jawaban dalam satu pesan teks berisi 1–2.000 karakter."

type DueDraft struct {
	ID, ReporterID string
	Revision       int
}
type Conversation interface {
	Draft() domain.Draft
	Clock() time.Time
	Save(context.Context, domain.Draft) (domain.Draft, error)
	Submit(context.Context, domain.Draft) (domain.Ticket, error)
	Queue(context.Context, domain.Notice) error
	Suppress(context.Context, string) error
}
type ConversationRepository interface {
	Admit(context.Context, domain.Message, func(Conversation) (string, error)) error
	Due(context.Context, int) ([]DueDraft, error)
	ExpireLocked(context.Context, DueDraft, func(Conversation) error) error
	RecordReceipt(context.Context, domain.Receipt) error
}
type Reporting struct{ repo ConversationRepository }

func NewReporting(repo ConversationRepository) *Reporting { return &Reporting{repo: repo} }
func (s *Reporting) Receive(ctx context.Context, message domain.Message) error {
	if message.ID == "" || len(message.ID) > 512 || message.SentAt.IsZero() || message.ReceivedAt.IsZero() {
		return domain.Invalid
	}
	phone, err := NormalizePhone(message.Phone)
	if err != nil {
		return err
	}
	message.Phone = phone
	var observed domain.Draft
	err = s.repo.Admit(ctx, message, func(session Conversation) (string, error) {
		observed = session.Draft()
		return processMessage(ctx, session, message)
	})
	if !errors.Is(err, domain.DraftWriteRejected) || !observed.State.Active() {
		return err
	}
	// The rejected transaction rolled back. Recheck the same draft before
	// terminalizing it; another transaction may have progressed it or saved a ticket.
	return s.repo.Admit(ctx, message, func(session Conversation) (string, error) {
		current := session.Draft()
		if current.ID != observed.ID || current.Revision != observed.Revision || !current.State.Active() {
			return "", err
		}
		if !session.Clock().Before(current.ExpiresAt) {
			return "expired", endDraft(ctx, session, current, domain.Expired, "inactivity")
		}
		return "failed", endDraft(ctx, session, current, domain.Failed, "storage_integrity")
	})
}
func processMessage(ctx context.Context, session Conversation, message domain.Message) (string, error) {
	draft := session.Draft()
	now := session.Clock()
	if !draft.LastMessage.IsZero() && message.SentAt.Before(draft.LastMessage) {
		return "older", nil
	}
	text := strings.TrimSpace(message.Text)
	command := ""
	if message.Kind == "text" && strings.HasPrefix(text, "/") {
		command = strings.ToLower(text)
	}
	expiredNow := draft.State.Active() && !now.Before(draft.ExpiresAt)
	if expiredNow {
		if err := endDraft(ctx, session, draft, domain.Expired, "inactivity"); err != nil {
			return "", err
		}
		draft.State = domain.Expired
	}
	if draft.State.Active() {
		return advanceDraft(ctx, session, draft, message, command)
	}
	switch {
	case message.Kind == "reaction":
		return "reaction", nil
	case command == "/report" && now.Before(message.SentAt.Add(Inactivity)):
		fresh, err := session.Save(ctx, domain.Draft{State: domain.Problem, LastMessage: message.SentAt, ExpiresAt: message.SentAt.Add(Inactivity), Revision: 1})
		if err != nil {
			return "", err
		}
		return "started", queue(ctx, session, message.ID, "prompt", problemPrompt, fresh.ID, "", fresh.State)
	case command == "/cancel" && !expiredNow:
		return "idle", queue(ctx, session, message.ID, "guidance", "Tidak ada laporan aktif. Kirim /report untuk memulai.", draft.ID, "", "")
	case expiredNow:
		return "expired", nil
	case draft.State == domain.Expired || draft.State == domain.Failed || command == "/report":
		return "restart_required", queue(ctx, session, message.ID, "guidance", "Sesi laporan telah berakhir. Kirim /report untuk memulai kembali.", draft.ID, "", "")
	default:
		return "idle", queue(ctx, session, message.ID, "guidance", guide, draft.ID, "", "")
	}
}
func advanceDraft(ctx context.Context, session Conversation, draft domain.Draft, message domain.Message, command string) (string, error) {
	if command == "/cancel" {
		draft.LastMessage = message.SentAt
		draft.ExpiresAt = message.SentAt.Add(Inactivity)
		return "cancelled", endDraft(ctx, session, draft, domain.Cancelled, message.ID)
	}
	draft.LastMessage = message.SentAt
	draft.ExpiresAt = message.SentAt.Add(Inactivity)
	draft.Revision++
	purpose, body, outcome := "guidance", answerGuide, "unsupported"
	answer, ok := clean(message.Text, reportFieldLimit)
	switch {
	case message.Kind == "reaction":
		_, err := session.Save(ctx, draft)
		return "reaction", err
	case command == "/report":
		purpose, body, outcome = "prompt", problemPrompt, "repeated"
		if draft.State == domain.Location {
			body = locationPrompt
		}
	case command != "":
		body, outcome = guide, "command_guidance"
	case ok && (message.Kind == "text" || message.Kind == "image"):
		if draft.State == domain.Location {
			draft.Location = answer
			draft.State = domain.Submitted
			ticket, err := session.Submit(ctx, draft)
			if err != nil {
				return "", err
			}
			summary := "Laporan " + ticket.Reference + " berhasil dicatat.\nKendala: " + ticket.Problem + "\nLokasi: " + ticket.Location
			return "submitted", queue(ctx, session, message.ID, "acknowledgment", summary, draft.ID, ticket.ID, "")
		}
		draft.Problem = answer
		draft.State = domain.Location
		purpose, body, outcome = "prompt", locationPrompt, "problem_saved"
	}
	_, err := session.Save(ctx, draft)
	if err != nil {
		return "", err
	}
	return outcome, queue(ctx, session, message.ID, purpose, body, draft.ID, "", draft.State)
}
func endDraft(ctx context.Context, session Conversation, draft domain.Draft, state domain.State, reason string) error {
	draft.State = state
	draft.Revision++
	draft.Reason = reason
	purpose, body := "expiration", expirationNotice
	if state == domain.Cancelled {
		draft.Reason = "user_cancelled"
		purpose, body = "cancel", "Laporan dibatalkan."
	}
	if _, err := session.Save(ctx, draft); err != nil {
		return err
	}
	if err := session.Suppress(ctx, draft.ID); err != nil {
		return err
	}
	return queue(ctx, session, purpose+":"+draft.ID, purpose, body, draft.ID, "", state)
}
func queue(ctx context.Context, session Conversation, key, purpose, body, draft, ticket string, state domain.State) error {
	chars := []rune(body)
	group := purpose + ":" + key
	for part, start := 0, 0; start < len(chars); part++ {
		end := min(start+3800, len(chars))
		if err := session.Queue(ctx, domain.Notice{Key: group + ":" + strconv.Itoa(part), Purpose: purpose, Body: string(chars[start:end]), SessionID: draft, TicketID: ticket, Group: group, State: state, Part: part}); err != nil {
			return err
		}
		start = end
	}
	return nil
}
func (s *Reporting) ExpireBatch(ctx context.Context, limit int) (int, error) {
	due, err := s.repo.Due(ctx, limit)
	if err != nil {
		return 0, err
	}
	for i, target := range due {
		err = s.repo.ExpireLocked(ctx, target, func(session Conversation) error {
			draft := session.Draft()
			if draft.ID != target.ID || draft.Revision != target.Revision || !draft.State.Active() || session.Clock().Before(draft.ExpiresAt) {
				return nil
			}
			return endDraft(ctx, session, draft, domain.Expired, "inactivity")
		})
		if err != nil {
			return i, err
		}
	}
	return len(due), nil
}
func (s *Reporting) Delivery(ctx context.Context, receipt domain.Receipt) error {
	if receipt.ID == "" || len(receipt.ID) > 512 || receipt.At.IsZero() {
		return domain.Invalid
	}
	switch receipt.Status {
	case "sent", "delivered", "read", "failed":
		return s.repo.RecordReceipt(ctx, receipt)
	}
	return nil
}

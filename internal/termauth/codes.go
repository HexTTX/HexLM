package termauth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/delivery"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Background sending: a few workers drain a bounded queue, so a slow mail server never holds a
// request and a flood of requests cannot pile up goroutines.
const (
	codeQueueSize   = 256
	codeWorkers     = 4
	codeSendTimeout = 30 * time.Second
)

// errCodeQueueFull fails a send the queue had no room for.
var errCodeQueueFull = errors.New("发送队列已满，请稍后再试")

// CodeJob is one verification code on its way out.
type CodeJob struct {
	LogID    string
	AppName  string
	Purpose  string
	Contact  services.CodeContact
	Code     string
	Channel  string
	Settings map[string]string
}

// CodeDelivery sends verification codes; Deliver must not block the request that queued the job.
type CodeDelivery interface {
	Deliver(job CodeJob)
}

// backgroundDelivery sends through the owner's own mail or SMS service and records the result in
// the send log.
//
// Concurrency: Safe for concurrent use; the queue is a channel and the workers start once.
type backgroundDelivery struct {
	db     *gorm.DB
	sender *delivery.Sender
	now    func() time.Time

	start sync.Once
	queue chan CodeJob
}

func newBackgroundDelivery(db *gorm.DB) *backgroundDelivery {
	return &backgroundDelivery{db: db, sender: delivery.NewSender(), now: time.Now, queue: make(chan CodeJob, codeQueueSize)}
}

func (d *backgroundDelivery) Deliver(job CodeJob) {
	d.start.Do(func() {
		for range codeWorkers {
			go d.work()
		}
	})
	select {
	case d.queue <- job:
	default:
		d.finish(job, errCodeQueueFull)
	}
}

func (d *backgroundDelivery) work() {
	for job := range d.queue {
		d.finish(job, sendCode(d.sender, job))
	}
}

func (d *backgroundDelivery) finish(job CodeJob, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), codeSendTimeout)
	defer cancel()
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("verification code send failed", zap.String("log_id", job.LogID), zap.String("channel", job.Channel), zap.Error(err))
	}
	if recordErr := services.NewVerifyCodeService(d.db).WithContext(ctx).Finish(job.LogID, err, d.now()); recordErr != nil && kit.Logger != nil {
		kit.Logger.Warn("verification code send result not recorded", zap.String("log_id", job.LogID), zap.Error(recordErr))
	}
}

// sendCode sends one code: a short mail naming the software, or the owner's SMS template with
// the code in it. Mainland SMS services take the number without its country code.
func sendCode(sender *delivery.Sender, job CodeJob) error {
	if job.Channel == models.SenderChannelSMS {
		_, err := sender.SMS(job.Settings, kit.NationalPhone(job.Contact.Normalized), job.Code)
		return err
	}
	return sender.Email(job.Settings, job.Contact.Normalized, codeMailSubject(job), codeMailBody(job))
}

func codeMailSubject(job CodeJob) string {
	return job.AppName + "验证码"
}

func codeMailBody(job CodeJob) string {
	action := "注册" + job.AppName
	if job.Purpose == models.VerifyPurposeRecover {
		action = "找回" + job.AppName + "的口令"
	}
	return fmt.Sprintf("你正在%s，验证码 %s，10 分钟内有效。如非本人操作，请忽略这封邮件。", action, job.Code)
}

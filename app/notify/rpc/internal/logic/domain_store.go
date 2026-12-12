package logic

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
)

// webhookTaskRecord 为代收域（t_notify_payin_task）与代付域（t_notify_payout_task）的统一内存承载结构，
// 让投递引擎、退避重试与人工补发逻辑保持零重复实现，底层仍严格读写各自物理分表。
type webhookTaskRecord struct {
	Domain            string
	Id                uint64
	NotifyNo          string
	TraceId           string
	BizType           int64
	EventType         string
	OrderNo           string
	MerchantOrderNo   string
	MerchantId        uint64
	AppId             uint64
	NotifyUrl         string
	SignType          string
	PayloadJson       sql.NullString
	Status            int64
	RetryCount        uint64
	MaxRetryCount     uint64
	ManualResendCount uint64
	NextRetryAt       time.Time
	LastHttpStatus    int64
	LastResponseBody  string
	LastError         string
	SucceededAt       sql.NullTime
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type webhookLogEntry struct {
	TaskId         uint64
	NotifyNo       string
	OrderNo        string
	MerchantId     uint64
	AttemptNo      uint64
	TriggerType    int64
	OperatorId     uint64
	RequestUrl     string
	RequestHeaders sql.NullString
	HttpStatus     int64
	ResponseBody   sql.NullString
	IsSuccess      int64
	ErrorMsg       string
	CostMs         uint64
	TraceId        string
}

func fromPayinTask(t *model.TNotifyPayinTask) *webhookTaskRecord {
	if t == nil {
		return nil
	}
	return &webhookTaskRecord{
		Domain:            dispatcher.BizDomainPayin,
		Id:                t.Id,
		NotifyNo:          t.NotifyNo,
		TraceId:           t.TraceId,
		BizType:           t.BizType,
		EventType:         t.EventType,
		OrderNo:           t.OrderNo,
		MerchantOrderNo:   t.MerchantOrderNo,
		MerchantId:        t.MerchantId,
		AppId:             t.AppId,
		NotifyUrl:         t.NotifyUrl,
		SignType:          t.SignType,
		PayloadJson:       t.PayloadJson,
		Status:            t.Status,
		RetryCount:        t.RetryCount,
		MaxRetryCount:     t.MaxRetryCount,
		ManualResendCount: t.ManualResendCount,
		NextRetryAt:       t.NextRetryAt,
		LastHttpStatus:    t.LastHttpStatus,
		LastResponseBody:  t.LastResponseBody,
		LastError:         t.LastError,
		SucceededAt:       t.SucceededAt,
		CreatedAt:         t.CreatedAt,
		UpdatedAt:         t.UpdatedAt,
	}
}

func (r *webhookTaskRecord) toPayinTask() *model.TNotifyPayinTask {
	return &model.TNotifyPayinTask{
		Id:                r.Id,
		NotifyNo:          r.NotifyNo,
		TraceId:           r.TraceId,
		BizType:           r.BizType,
		EventType:         r.EventType,
		OrderNo:           r.OrderNo,
		MerchantOrderNo:   r.MerchantOrderNo,
		MerchantId:        r.MerchantId,
		AppId:             r.AppId,
		NotifyUrl:         r.NotifyUrl,
		SignType:          r.SignType,
		PayloadJson:       r.PayloadJson,
		Status:            r.Status,
		RetryCount:        r.RetryCount,
		MaxRetryCount:     r.MaxRetryCount,
		ManualResendCount: r.ManualResendCount,
		NextRetryAt:       r.NextRetryAt,
		LastHttpStatus:    r.LastHttpStatus,
		LastResponseBody:  r.LastResponseBody,
		LastError:         r.LastError,
		SucceededAt:       r.SucceededAt,
		CreatedAt:         r.CreatedAt,
		UpdatedAt:         r.UpdatedAt,
	}
}

func fromPayoutTask(t *model.TNotifyPayoutTask) *webhookTaskRecord {
	if t == nil {
		return nil
	}
	return &webhookTaskRecord{
		Domain:            dispatcher.BizDomainPayout,
		Id:                t.Id,
		NotifyNo:          t.NotifyNo,
		TraceId:           t.TraceId,
		BizType:           t.BizType,
		EventType:         t.EventType,
		OrderNo:           t.OrderNo,
		MerchantOrderNo:   t.MerchantOrderNo,
		MerchantId:        t.MerchantId,
		AppId:             t.AppId,
		NotifyUrl:         t.NotifyUrl,
		SignType:          t.SignType,
		PayloadJson:       t.PayloadJson,
		Status:            t.Status,
		RetryCount:        t.RetryCount,
		MaxRetryCount:     t.MaxRetryCount,
		ManualResendCount: t.ManualResendCount,
		NextRetryAt:       t.NextRetryAt,
		LastHttpStatus:    t.LastHttpStatus,
		LastResponseBody:  t.LastResponseBody,
		LastError:         t.LastError,
		SucceededAt:       t.SucceededAt,
		CreatedAt:         t.CreatedAt,
		UpdatedAt:         t.UpdatedAt,
	}
}

func (r *webhookTaskRecord) toPayoutTask() *model.TNotifyPayoutTask {
	return &model.TNotifyPayoutTask{
		Id:                r.Id,
		NotifyNo:          r.NotifyNo,
		TraceId:           r.TraceId,
		BizType:           r.BizType,
		EventType:         r.EventType,
		OrderNo:           r.OrderNo,
		MerchantOrderNo:   r.MerchantOrderNo,
		MerchantId:        r.MerchantId,
		AppId:             r.AppId,
		NotifyUrl:         r.NotifyUrl,
		SignType:          r.SignType,
		PayloadJson:       r.PayloadJson,
		Status:            r.Status,
		RetryCount:        r.RetryCount,
		MaxRetryCount:     r.MaxRetryCount,
		ManualResendCount: r.ManualResendCount,
		NextRetryAt:       r.NextRetryAt,
		LastHttpStatus:    r.LastHttpStatus,
		LastResponseBody:  r.LastResponseBody,
		LastError:         r.LastError,
		SucceededAt:       r.SucceededAt,
		CreatedAt:         r.CreatedAt,
		UpdatedAt:         r.UpdatedAt,
	}
}

func claimTaskForSending(ctx context.Context, svcCtx *svc.ServiceContext, task *webhookTaskRecord) (bool, error) {
	if task.Domain == dispatcher.BizDomainPayout {
		return svcCtx.PayoutTaskModel.ClaimForSendingCAS(ctx, task.toPayoutTask())
	}
	return svcCtx.PayinTaskModel.ClaimForSendingCAS(ctx, task.toPayinTask())
}

func updateTaskRecord(ctx context.Context, svcCtx *svc.ServiceContext, task *webhookTaskRecord) error {
	if task.Domain == dispatcher.BizDomainPayout {
		return svcCtx.PayoutTaskModel.Update(ctx, task.toPayoutTask())
	}
	return svcCtx.PayinTaskModel.Update(ctx, task.toPayinTask())
}

func insertLogEntry(ctx context.Context, svcCtx *svc.ServiceContext, domain string, entry webhookLogEntry) error {
	if domain == dispatcher.BizDomainPayout {
		_, err := svcCtx.PayoutLogModel.Insert(ctx, &model.TNotifyPayoutLog{
			TaskId:         entry.TaskId,
			NotifyNo:       entry.NotifyNo,
			OrderNo:        entry.OrderNo,
			MerchantId:     entry.MerchantId,
			AttemptNo:      entry.AttemptNo,
			TriggerType:    entry.TriggerType,
			OperatorId:     entry.OperatorId,
			RequestUrl:     entry.RequestUrl,
			RequestHeaders: entry.RequestHeaders,
			HttpStatus:     entry.HttpStatus,
			ResponseBody:   entry.ResponseBody,
			IsSuccess:      entry.IsSuccess,
			ErrorMsg:       entry.ErrorMsg,
			CostMs:         entry.CostMs,
			TraceId:        entry.TraceId,
		})
		return err
	}
	_, err := svcCtx.PayinLogModel.Insert(ctx, &model.TNotifyPayinLog{
		TaskId:         entry.TaskId,
		NotifyNo:       entry.NotifyNo,
		OrderNo:        entry.OrderNo,
		MerchantId:     entry.MerchantId,
		AttemptNo:      entry.AttemptNo,
		TriggerType:    entry.TriggerType,
		OperatorId:     entry.OperatorId,
		RequestUrl:     entry.RequestUrl,
		RequestHeaders: entry.RequestHeaders,
		HttpStatus:     entry.HttpStatus,
		ResponseBody:   entry.ResponseBody,
		IsSuccess:      entry.IsSuccess,
		ErrorMsg:       entry.ErrorMsg,
		CostMs:         entry.CostMs,
		TraceId:        entry.TraceId,
	})
	return err
}

// findTaskByNotifyNo 按单号前缀优先直查对应分表（NI->代收域, NO->代付域）；历史 NT 前缀依次探测两表。
func findTaskByNotifyNo(ctx context.Context, svcCtx *svc.ServiceContext, notifyNo string) (*webhookTaskRecord, error) {
	switch dispatcher.InferDomainFromRef(notifyNo, "") {
	case dispatcher.BizDomainPayin:
		t, err := svcCtx.PayinTaskModel.FindOneByNotifyNo(ctx, notifyNo)
		if err != nil {
			return nil, err
		}
		return fromPayinTask(t), nil
	case dispatcher.BizDomainPayout:
		t, err := svcCtx.PayoutTaskModel.FindOneByNotifyNo(ctx, notifyNo)
		if err != nil {
			return nil, err
		}
		return fromPayoutTask(t), nil
	default:
		if t, err := svcCtx.PayinTaskModel.FindOneByNotifyNo(ctx, notifyNo); err == nil {
			return fromPayinTask(t), nil
		} else if !errors.Is(err, model.ErrNotFound) {
			return nil, err
		}
		t, err := svcCtx.PayoutTaskModel.FindOneByNotifyNo(ctx, notifyNo)
		if err != nil {
			return nil, err
		}
		return fromPayoutTask(t), nil
	}
}

// findLatestTaskByOrderNo 按业务订单号查找对应分表中最新的一条正式通知任务（支持按 biz_domain 或单号前缀直查单表）。
func findLatestTaskByOrderNo(ctx context.Context, svcCtx *svc.ServiceContext, orderNo, bizDomain string) (*webhookTaskRecord, error) {
	if svcCtx == nil || svcCtx.DB == nil {
		return nil, model.ErrNotFound
	}
	domain := dispatcher.NormalizeBizDomain(bizDomain)
	if domain == "" {
		domain = dispatcher.InferDomainFromRef("", orderNo)
	}
	queryTable := func(table string) (string, error) {
		var notifyNo string
		err := svcCtx.DB.QueryRowCtx(ctx, &notifyNo,
			"SELECT `notify_no` FROM `"+table+"` WHERE `order_no` = ? ORDER BY `id` DESC LIMIT 1", orderNo)
		if err != nil {
			return "", err
		}
		return notifyNo, nil
	}
	switch domain {
	case dispatcher.BizDomainPayin:
		nno, err := queryTable("t_notify_payin_task")
		if err != nil {
			return nil, err
		}
		t, err := svcCtx.PayinTaskModel.FindOneByNotifyNo(ctx, nno)
		if err != nil {
			return nil, err
		}
		return fromPayinTask(t), nil
	case dispatcher.BizDomainPayout:
		nno, err := queryTable("t_notify_payout_task")
		if err != nil {
			return nil, err
		}
		t, err := svcCtx.PayoutTaskModel.FindOneByNotifyNo(ctx, nno)
		if err != nil {
			return nil, err
		}
		return fromPayoutTask(t), nil
	default:
		if nno, err := queryTable("t_notify_payin_task"); err == nil && nno != "" {
			if t, fErr := svcCtx.PayinTaskModel.FindOneByNotifyNo(ctx, nno); fErr == nil {
				return fromPayinTask(t), nil
			}
		}
		nno, err := queryTable("t_notify_payout_task")
		if err != nil {
			return nil, err
		}
		t, err := svcCtx.PayoutTaskModel.FindOneByNotifyNo(ctx, nno)
		if err != nil {
			return nil, err
		}
		return fromPayoutTask(t), nil
	}
}

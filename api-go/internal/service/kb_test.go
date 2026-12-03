package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/service"
)

type fakeKBRepo struct {
	docs    map[uint64]*model.Document
	chunks  map[uint64][]model.Chunk
	seq     uint64
	updates []map[string]any
	softDel []uint64
}

func newFakeKBRepo() *fakeKBRepo {
	return &fakeKBRepo{docs: map[uint64]*model.Document{}, chunks: map[uint64][]model.Chunk{}}
}

func (f *fakeKBRepo) Create(_ context.Context, doc *model.Document) error {
	f.seq++
	doc.ID = f.seq
	copyDoc := *doc
	f.docs[doc.ID] = &copyDoc
	return nil
}

func (f *fakeKBRepo) Update(_ context.Context, id uint64, fields map[string]any) error {
	f.updates = append(f.updates, fields)
	doc, ok := f.docs[id]
	if !ok {
		return errors.New("not found")
	}
	if v, ok := fields["status"].(model.Status); ok {
		doc.Status = v
	}
	if v, ok := fields["current_version"].(string); ok {
		doc.CurrentVersion = v
	}
	if v, ok := fields["title"].(string); ok {
		doc.Title = v
	}
	return nil
}

func (f *fakeKBRepo) Get(_ context.Context, id uint64) (*model.Document, error) {
	doc, ok := f.docs[id]
	if !ok {
		return nil, nil
	}
	copyDoc := *doc
	return &copyDoc, nil
}

func (f *fakeKBRepo) SoftDelete(_ context.Context, id uint64) error {
	f.softDel = append(f.softDel, id)
	return nil
}

func (f *fakeKBRepo) List(_ context.Context, _ service.ListFilter) ([]model.Document, int64, error) {
	items := make([]model.Document, 0, len(f.docs))
	for _, doc := range f.docs {
		items = append(items, *doc)
	}
	return items, int64(len(items)), nil
}

func (f *fakeKBRepo) ListChunks(_ context.Context, docID uint64, _ string) ([]model.Chunk, error) {
	return f.chunks[docID], nil
}

func (f *fakeKBRepo) ListCategories(_ context.Context, _ string) ([]model.Category, error) {
	return []model.Category{{ID: 1, KbType: model.KbHandbook, Name: "假期管理"}}, nil
}

type fakeAudit struct {
	entries []service.AuditEntry
}

func (f *fakeAudit) Write(_ context.Context, entry service.AuditEntry) error {
	f.entries = append(f.entries, entry)
	return nil
}

type fakeVectorCleaner struct {
	deleted []string
	err     error
}

func (f *fakeVectorCleaner) DeleteByDoc(_ context.Context, docID string, version string) error {
	if f.err != nil {
		return f.err
	}
	f.deleted = append(f.deleted, docID+":"+version)
	return nil
}

type fakeSubmitter struct {
	calls int
	err   error
}

func (f *fakeSubmitter) Submit(_ context.Context, docID uint64, _ uint64, _ string, _ map[string]any) (*service.SubmitResult, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &service.SubmitResult{TaskID: docID * 10, Status: string(model.StatusPending)}, nil
}

func newKBService() (*service.KBService, *fakeKBRepo, *fakeAudit, *fakeVectorCleaner, *fakeSubmitter) {
	repo := newFakeKBRepo()
	audit := &fakeAudit{}
	vectors := &fakeVectorCleaner{}
	tasks := &fakeSubmitter{}
	svc := service.NewKBService(repo, audit, vectors, tasks, nil)
	return svc, repo, audit, vectors, tasks
}

var operator = &auth.Identity{UserID: 1, UserName: "管理员", Role: auth.RoleAdmin, LoggedIn: true}

func TestKbCreate_ServiceScopeLocked(t *testing.T) {
	svc, repo, _, _, _ := newKBService()
	_, err := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "客服 FAQ", KbType: model.KbService, Scope: model.ScopeStaff, Content: "退货政策",
	}, operator)
	if !errors.Is(err, service.ErrScopeLocked) {
		t.Fatalf("客服库 scope=staff 必须拒绝，实际 %v", err)
	}
	if len(repo.docs) != 0 {
		t.Fatal("校验失败不得落库")
	}
}

func TestScopeLock_AllowsPublicServiceDoc(t *testing.T) {
	svc, repo, _, _, tasks := newKBService()
	result, err := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "客服 FAQ", KbType: model.KbService, Scope: model.ScopePublic, Content: "退货政策",
	}, operator)
	if err != nil {
		t.Fatalf("客服库 public 应允许: %v", err)
	}
	if result.ID == 0 || len(repo.docs) != 1 {
		t.Fatal("应创建条目")
	}
	if tasks.calls != 1 {
		t.Fatalf("创建后应自动入队，实际 %d 次", tasks.calls)
	}
}

func TestKbCreate_ConfidentialRequiresDept(t *testing.T) {
	svc, _, _, _, _ := newKBService()
	_, err := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "薪酬机密", KbType: model.KbHandbook, Scope: model.ScopeConfidential, DeptID: 0, Content: "薪资结构",
	}, operator)
	if !errors.Is(err, service.ErrDeptRequired) {
		t.Fatalf("机密条目缺部门必须拒绝，实际 %v", err)
	}
}

func TestKbCreate_WritesAuditLog(t *testing.T) {
	svc, _, audit, _, _ := newKBService()
	if _, err := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "员工手册", KbType: model.KbHandbook, Scope: model.ScopeStaff, Content: "年假规定",
	}, operator); err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if len(audit.entries) != 1 {
		t.Fatalf("写操作必须落审计，实际 %d 条", len(audit.entries))
	}
	entry := audit.entries[0]
	if entry.Action != "kb.create" || entry.UserID != 1 || entry.TargetType != "document" {
		t.Fatalf("审计字段不完整: %+v", entry)
	}
}

func TestKbUpdate_ResetsPendingAndEnqueues(t *testing.T) {
	svc, repo, audit, vectors, tasks := newKBService()
	created, err := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "员工手册", KbType: model.KbHandbook, Scope: model.ScopeStaff, Content: "年假规定",
	}, operator)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	repo.docs[created.ID].Status = model.StatusDone

	newTitle := "员工手册 v2"
	result, err := svc.Update(context.Background(), created.ID, service.UpdateDocumentInput{Title: &newTitle}, operator)
	if err != nil {
		t.Fatalf("修改失败: %v", err)
	}
	if result.Status != string(model.StatusPending) {
		t.Fatalf("修改后应重置为待处理，实际 %s", result.Status)
	}
	if repo.docs[created.ID].CurrentVersion != "v2" {
		t.Fatalf("版本应升为 v2，实际 %s", repo.docs[created.ID].CurrentVersion)
	}
	if len(vectors.deleted) != 1 {
		t.Fatalf("换版本必须清旧向量，实际 %v", vectors.deleted)
	}
	if tasks.calls < 2 {
		t.Fatalf("修改后应重新入队，实际提交 %d 次", tasks.calls)
	}
	if len(audit.entries) < 2 {
		t.Fatalf("修改必须写审计，实际 %d 条", len(audit.entries))
	}
}

func TestKbDelete_CleansVectorsAndInvalidates(t *testing.T) {
	svc, repo, audit, vectors, _ := newKBService()
	created, _ := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "旧制度", KbType: model.KbWork, Scope: model.ScopeStaff, Content: "会议纪要",
	}, operator)

	if err := svc.Delete(context.Background(), created.ID, operator); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if len(vectors.deleted) != 1 || vectors.deleted[0] != "1:v1" {
		t.Fatalf("删除前必须清向量，实际 %v", vectors.deleted)
	}
	if repo.docs[created.ID].Status != model.StatusInvalid {
		t.Fatalf("删除后条目应为已失效，实际 %s", repo.docs[created.ID].Status)
	}
	if len(repo.softDel) != 1 {
		t.Fatal("应软删条目")
	}
	if len(audit.entries) < 2 {
		t.Fatal("删除必须写审计")
	}
}

func TestKbDelete_VectorFailureAborts(t *testing.T) {
	svc, repo, _, vectors, _ := newKBService()
	created, _ := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "旧制度", KbType: model.KbWork, Scope: model.ScopeStaff, Content: "会议纪要",
	}, operator)
	vectors.err = errors.New("ai-service 超时")

	err := svc.Delete(context.Background(), created.ID, operator)
	if !errors.Is(err, service.ErrVectorCleanFail) {
		t.Fatalf("向量清理失败必须中止删除，实际 %v", err)
	}
	if repo.docs[created.ID].Status == model.StatusInvalid {
		t.Fatal("向量未清理成功时不得置已失效")
	}
}

func TestKbDelete_NotFound(t *testing.T) {
	svc, _, _, _, _ := newKBService()
	if err := svc.Delete(context.Background(), 999, operator); !errors.Is(err, service.ErrDocNotFound) {
		t.Fatalf("不存在条目应返回 404 语义，实际 %v", err)
	}
}

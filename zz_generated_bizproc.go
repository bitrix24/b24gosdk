package b24gosdk

import (
	"context"
	"encoding/json"
	"io"
)

type BizprocScope struct {
	core             *Core
	activity         *BizprocActivityService
	event            *BizprocEventService
	robot            *BizprocRobotService
	task             *BizprocTaskService
	workflow         *BizprocWorkflowService
	workflowTemplate *BizprocWorkflowTemplateService
}

func newBizprocScope(core *Core) *BizprocScope {
	s := &BizprocScope{core: core}
	s.activity = &BizprocActivityService{core: core}
	s.event = &BizprocEventService{core: core}
	s.robot = &BizprocRobotService{core: core}
	s.task = &BizprocTaskService{core: core}
	s.workflow = &BizprocWorkflowService{core: core}
	s.workflowTemplate = &BizprocWorkflowTemplateService{core: core}
	return s
}

func (s *BizprocScope) Activity() *BizprocActivityService {
	return s.activity
}

func (s *BizprocScope) Event() *BizprocEventService {
	return s.event
}

func (s *BizprocScope) Robot() *BizprocRobotService {
	return s.robot
}

func (s *BizprocScope) Task() *BizprocTaskService {
	return s.task
}

func (s *BizprocScope) Workflow() *BizprocWorkflowService {
	return s.workflow
}

func (s *BizprocScope) WorkflowTemplate() *BizprocWorkflowTemplateService {
	return s.workflowTemplate
}

type BizprocActivityService struct {
	core *Core
}

func (s *BizprocActivityService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.activity.add", params)
}

func (s *BizprocActivityService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.activity.delete", params)
}

func (s *BizprocActivityService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.activity.list", params)
}

func (s *BizprocActivityService) Log(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.activity.log", params)
}

func (s *BizprocActivityService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.activity.update", params)
}

type BizprocEventService struct {
	core *Core
}

func (s *BizprocEventService) Send(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.event.send", params)
}

type BizprocRobotService struct {
	core *Core
}

func (s *BizprocRobotService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.robot.add", params)
}

func (s *BizprocRobotService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.robot.delete", params)
}

func (s *BizprocRobotService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.robot.list", params)
}

func (s *BizprocRobotService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.robot.update", params)
}

type BizprocTaskService struct {
	core *Core
}

func (s *BizprocTaskService) Complete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.task.complete", params)
}

func (s *BizprocTaskService) Delegate(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.task.delegate", params)
}

func (s *BizprocTaskService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.task.list", params)
}

type BizprocWorkflowService struct {
	core *Core
}

func (s *BizprocWorkflowService) Instances(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.workflow.instances", params)
}

func (s *BizprocWorkflowService) Kill(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.workflow.kill", params)
}

func (s *BizprocWorkflowService) Start(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.workflow.start", params)
}

func (s *BizprocWorkflowService) Terminate(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.workflow.terminate", params)
}

type BizprocWorkflowTemplateService struct {
	core *Core
}

func (s *BizprocWorkflowTemplateService) Add(ctx context.Context, params map[string]string, files map[string]io.Reader) (json.RawMessage, error) {
	return s.core.CallMultipart(ctx, "bizproc.workflow.template.add", params, files)
}

func (s *BizprocWorkflowTemplateService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.workflow.template.delete", params)
}

func (s *BizprocWorkflowTemplateService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.workflow.template.list", params)
}

func (s *BizprocWorkflowTemplateService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "bizproc.workflow.template.update", params)
}

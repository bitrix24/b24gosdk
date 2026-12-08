// Package tasks wraps selected task methods in Bitrix24 REST 3.0.
package tasks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/internal/rest"
	"github.com/bitrix24/b24gosdk/restv3"
)

// Client calls task methods through the SDK core.
type Client struct {
	core *b24.Core
}

// New creates a task client. The core must use a REST 3.0 endpoint (/rest/api/).
func New(core *b24.Core) *Client {
	return &Client{core: core}
}

// GetParams contains the parameters of tasks.task.get.
type GetParams struct {
	ID b24.ID
	// Select may include paths such as "responsible.name". Leave it nil to
	// request the default fields.
	Select []string
}

// ListParams contains the parameters of tasks.task.list.
type ListParams struct {
	// Select may include paths such as "group.name". Leave it nil to request
	// only identifiers.
	Select     []string
	Filter     restv3.Filter
	Order      restv3.Order
	Pagination *restv3.Pagination
}

// Task contains commonly selected task fields. Fields outside Select may be
// absent. Raw preserves the original object, including selected related
// objects and custom fields.
type Task struct {
	ID            b24.ID          `json:"id"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Status        string          `json:"status"`
	Priority      string          `json:"priority"`
	Deadline      *string         `json:"deadline"`
	CreatorID     b24.ID          `json:"creatorId"`
	ResponsibleID b24.ID          `json:"responsibleId"`
	GroupID       b24.ID          `json:"groupId"`
	Raw           json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes a task and keeps its original JSON object.
func (t *Task) UnmarshalJSON(data []byte) error {
	if t == nil {
		return errors.New("b24gosdk: cannot decode into a nil task")
	}
	if b24.Result(data).Kind() != b24.KindObject {
		return errors.New("b24gosdk: expected a task object")
	}
	type fields Task
	var task fields
	if err := json.Unmarshal(data, &task); err != nil {
		return err
	}
	task.Raw = bytes.Clone(data)
	*t = Task(task)
	return nil
}

// Get calls tasks.task.get to retrieve a task by ID.
func (c *Client) Get(ctx context.Context, params GetParams, opts ...b24.CallOption) (*Task, error) {
	const method = "tasks.task.get"
	wire := b24.Params{"id": params.ID}
	if params.Select != nil {
		wire["select"] = params.Select
	}

	return c.callTask(ctx, method, wire, opts...)
}

// List calls tasks.task.list and returns one page selected by Pagination.
func (c *Client) List(ctx context.Context, params ListParams, opts ...b24.CallOption) ([]Task, error) {
	const method = "tasks.task.list"
	wire := b24.Params{}
	if params.Select != nil {
		wire["select"] = params.Select
	}
	if params.Filter != nil {
		wire["filter"] = params.Filter
	}
	if params.Order != nil {
		wire["order"] = params.Order
	}
	if params.Pagination != nil {
		wire["pagination"] = params.Pagination
	}

	raw, err := c.call(ctx, method, wire, "items", b24.KindArray, opts...)
	if err != nil {
		return nil, err
	}
	var tasks []Task
	if err := json.Unmarshal(raw, &tasks); err != nil {
		return nil, fmt.Errorf("b24gosdk: %s: decode tasks: %w", method, err)
	}
	return tasks, nil
}

func (c *Client) callTask(ctx context.Context, method string, params b24.Params, opts ...b24.CallOption) (*Task, error) {
	raw, err := c.call(ctx, method, params, "item", b24.KindObject, opts...)
	if err != nil {
		return nil, err
	}
	var task Task
	if err := json.Unmarshal(raw, &task); err != nil {
		return nil, fmt.Errorf("b24gosdk: %s: decode task: %w", method, err)
	}
	return &task, nil
}

func (c *Client) call(ctx context.Context, method string, params b24.Params, key string, kind b24.Kind, opts ...b24.CallOption) (json.RawMessage, error) {
	if c == nil || !rest.IsV3(c.core.BaseURL()) {
		return nil, fmt.Errorf("b24gosdk: %s requires a REST 3.0 endpoint (/rest/api/)", method)
	}
	result, err := c.core.CallJSON(ctx, method, params, opts...)
	if err != nil {
		return nil, err
	}
	raw, ok := b24.Unwrap(result, key)
	if !ok || b24.Result(raw).Kind() != kind {
		return nil, fmt.Errorf("b24gosdk: %s: expected %s at result.%s", method, kind, key)
	}
	return raw, nil
}

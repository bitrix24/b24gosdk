package tasks

import (
	"context"
	"encoding/json"
	"fmt"

	b24 "github.com/bitrix24/b24gosdk"
)

// AddParams contains the required fields and optional details of a new task.
type AddParams struct {
	Title         string
	CreatorID     b24.ID
	ResponsibleID b24.ID
	Fields        TaskFields
}

// UpdateParams identifies the task and supplies the fields to update.
// Leave Title and ResponsibleID nil to omit them.
type UpdateParams struct {
	ID            b24.ID
	Title         *string
	ResponsibleID *b24.ID
	Fields        TaskFields
}

// TaskFields contains optional fields accepted by task writes. Nil pointers and
// slices leave the field omitted, and non-nil values are sent even when empty
// or zero. Dates use the API's ISO 8601 format.
type TaskFields struct {
	Description          *string
	Priority             *string
	Deadline             *string
	StartPlan            *string
	EndPlan              *string
	GroupID              *b24.ID
	StageID              *b24.ID
	ParentID             *b24.ID
	NeedsControl         *bool
	AllowsChangeDeadline *bool
	AllowsTimeTracking   *bool
	RequireResult        *bool
	FileIDs              []b24.ID
	CRMItemIDs           []string
	Mark                 *string

	// Extra sends additional fields accepted by the method. Use a nil value
	// to send JSON null for a nullable field, for example {"deadline": nil}.
	// Explicitly supplied typed values take precedence over Extra.
	Extra b24.Params
}

// Add calls tasks.task.add and returns the newly created task. Ambiguous
// failures use Core's normal write semantics.
func (c *Client) Add(ctx context.Context, params AddParams, opts ...b24.CallOption) (*Task, error) {
	const method = "tasks.task.add"
	fields := params.Fields.params()
	fields["title"] = params.Title
	fields["creatorId"] = params.CreatorID
	fields["responsibleId"] = params.ResponsibleID
	task, err := c.callTask(ctx, method, b24.Params{"fields": fields}, opts...)
	if err != nil {
		return nil, err
	}
	if task.ID <= 0 {
		return nil, fmt.Errorf("b24gosdk: %s: expected a positive result.item.id", method)
	}
	return task, nil
}

// Update calls tasks.task.update and returns the server's success flag.
func (c *Client) Update(ctx context.Context, params UpdateParams, opts ...b24.CallOption) (bool, error) {
	const method = "tasks.task.update"
	fields := params.Fields.params()
	putField(fields, "title", params.Title)
	putField(fields, "responsibleId", params.ResponsibleID)

	wire := b24.Params{"id": params.ID, "fields": fields}
	return c.callSuccess(ctx, method, wire, opts...)
}

// Delete calls tasks.task.delete on REST 3.0 and returns the server's success flag.
func (c *Client) Delete(ctx context.Context, id b24.ID, opts ...b24.CallOption) (bool, error) {
	return c.callSuccess(ctx, "tasks.task.delete", b24.Params{"id": id}, opts...)
}

func (c *Client) callSuccess(ctx context.Context, method string, wire b24.Params, opts ...b24.CallOption) (bool, error) {
	raw, err := c.call(ctx, method, wire, "result", b24.KindBool, opts...)
	if err != nil {
		return false, err
	}
	var success bool
	if err := json.Unmarshal(raw, &success); err != nil {
		return false, fmt.Errorf("b24gosdk: %s: decode success flag: %w", method, err)
	}
	return success, nil
}

func (f TaskFields) params() b24.Params {
	fields := make(b24.Params, len(f.Extra))
	for key, value := range f.Extra {
		fields[key] = value
	}
	putField(fields, "description", f.Description)
	putField(fields, "priority", f.Priority)
	putField(fields, "deadline", f.Deadline)
	putField(fields, "startPlan", f.StartPlan)
	putField(fields, "endPlan", f.EndPlan)
	putField(fields, "groupId", f.GroupID)
	putField(fields, "stageId", f.StageID)
	putField(fields, "parentId", f.ParentID)
	putField(fields, "needsControl", f.NeedsControl)
	putField(fields, "allowsChangeDeadline", f.AllowsChangeDeadline)
	putField(fields, "allowsTimeTracking", f.AllowsTimeTracking)
	putField(fields, "requireResult", f.RequireResult)
	putField(fields, "mark", f.Mark)
	if f.FileIDs != nil {
		fields["fileIds"] = f.FileIDs
	}
	if f.CRMItemIDs != nil {
		fields["crmItemIds"] = f.CRMItemIDs
	}
	return fields
}

func putField[T any](fields b24.Params, key string, value *T) {
	if value != nil {
		fields[key] = *value
	}
}

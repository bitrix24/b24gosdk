// Package user provides typed wrappers for Bitrix24's user and profile methods
// on a /rest/ endpoint.
package user

import (
	"context"
	"encoding/json"
	"fmt"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/internal/rest"
)

// Client calls user methods through the supplied SDK core.
type Client struct {
	core *b24.Core
}

// New creates a user client. Use the core of a client configured with a /rest/
// webhook URL or application endpoint.
func New(core *b24.Core) *Client { return &Client{core: core} }

// BasicProfile contains the current user's basic profile fields.
type BasicProfile struct {
	ID             b24.ID  `json:"ID"`
	Admin          bool    `json:"ADMIN"`
	Name           string  `json:"NAME"`
	LastName       string  `json:"LAST_NAME"`
	PersonalGender string  `json:"PERSONAL_GENDER"`
	TimeZone       *string `json:"TIME_ZONE"`
	PersonalPhoto  string  `json:"PERSONAL_PHOTO"`
}

// User is a user profile returned by Current or Get. The scope of the token
// and the selected fields determine which values are returned.
type User struct {
	ID            b24.ID   `json:"ID"`
	Active        *bool    `json:"ACTIVE"`
	Name          string   `json:"NAME"`
	LastName      string   `json:"LAST_NAME"`
	SecondName    string   `json:"SECOND_NAME"`
	Email         string   `json:"EMAIL"`
	WorkPosition  string   `json:"WORK_POSITION"`
	PersonalPhoto string   `json:"PERSONAL_PHOTO"`
	DepartmentIDs []b24.ID `json:"UF_DEPARTMENT"`
	Type          string   `json:"USER_TYPE"`

	// Raw is the original user object, including fields such as UF_USR_*.
	Raw json.RawMessage `json:"-"`
}

// GetParams contains optional filters, ordering, and paging for user.get.
type GetParams struct {
	// Filter maps field names (including operator prefixes) to values.
	Filter b24.Params
	// Select limits the fields returned, using REST field names or masks.
	Select []string
	// Sort is the field to order by. Set Order to apply it.
	Sort string
	// Order is ASC or DESC.
	Order string
	// AdminMode controls whether administrators see users from all groups.
	AdminMode *bool
	// ImageResize can be small, medium, or large.
	ImageResize string
	// Start is the page offset. An omitted offset starts at the first page;
	// -1 requests the first page without counting all matching users.
	Start *int
}

// GetResult is one page of user.get. Next is nil when no next page is reported.
// Total is nil when the server does not include a count.
type GetResult struct {
	Users []User
	Next  *int
	Total *int
}

// Profile calls profile. Bitrix24 returns an empty array for an inactive user;
// in that case Profile returns a nil profile and a nil error.
func (c *Client) Profile(ctx context.Context, opts ...b24.CallOption) (*BasicProfile, error) {
	const method = "profile"
	res, err := c.call(ctx, method, nil, opts...)
	if err != nil {
		return nil, err
	}
	if b24.Result(res.Result).Kind() == b24.KindArray && b24.IsEmpty(res.Result) {
		return nil, nil
	}
	var profile BasicProfile
	if err := decodeObject(method, res.Result, &profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

// Current calls user.current for the user represented by the client's token.
func (c *Client) Current(ctx context.Context, opts ...b24.CallOption) (*User, error) {
	const method = "user.current"
	res, err := c.call(ctx, method, nil, opts...)
	if err != nil {
		return nil, err
	}
	var user User
	if err := decodeObject(method, res.Result, &user); err != nil {
		return nil, err
	}
	user.Raw = res.Result
	return &user, nil
}

// Get calls user.get and returns one page of users matching the parameters.
func (c *Client) Get(ctx context.Context, params GetParams, opts ...b24.CallOption) (*GetResult, error) {
	const method = "user.get"
	res, err := c.call(ctx, method, params.restParams(), opts...)
	if err != nil {
		return nil, err
	}
	if b24.Result(res.Result).Kind() != b24.KindArray {
		return nil, fmt.Errorf("b24gosdk: %s: expected an array result", method)
	}
	var objects []json.RawMessage
	if err := json.Unmarshal(res.Result, &objects); err != nil {
		return nil, fmt.Errorf("b24gosdk: %s: decode result: %w", method, err)
	}
	users := make([]User, len(objects))
	for i, raw := range objects {
		if err := decodeObject(method, raw, &users[i]); err != nil {
			return nil, err
		}
		users[i].Raw = raw
	}
	return &GetResult{Users: users, Next: res.Next, Total: res.Total}, nil
}

func (c *Client) call(ctx context.Context, method string, params any, opts ...b24.CallOption) (*b24.CallResult, error) {
	if c == nil || c.core == nil {
		return nil, fmt.Errorf("b24gosdk: %s: user client has no core", method)
	}
	if rest.IsV3(c.core.BaseURL()) {
		return nil, fmt.Errorf("b24gosdk: %s: user client requires a /rest/ endpoint", method)
	}
	return c.core.Call(ctx, method, params, opts...)
}

func (p GetParams) restParams() b24.Params {
	params := b24.Params{}
	if p.Filter != nil {
		params["filter"] = p.Filter
	}
	if p.Select != nil {
		params["select"] = p.Select
	}
	if p.Sort != "" {
		params["sort"] = p.Sort
	}
	if p.Order != "" {
		params["order"] = p.Order
	}
	if p.AdminMode != nil {
		params["ADMIN_MODE"] = *p.AdminMode
	}
	if p.ImageResize != "" {
		params["IMAGE_RESIZE"] = p.ImageResize
	}
	if p.Start != nil {
		params["start"] = *p.Start
	}
	return params
}

func decodeObject(method string, raw json.RawMessage, value any) error {
	if b24.Result(raw).Kind() != b24.KindObject {
		return fmt.Errorf("b24gosdk: %s: expected an object in result", method)
	}
	if err := json.Unmarshal(raw, value); err != nil {
		return fmt.Errorf("b24gosdk: %s: decode result: %w", method, err)
	}
	return nil
}

// Admin reports whether the current user can manage application settings
// (user.admin). This is not a general permission check for other methods.
func (c *Client) Admin(ctx context.Context, opts ...b24.CallOption) (bool, error) {
	const method = "user.admin"
	res, err := c.call(ctx, method, nil, opts...)
	if err != nil {
		return false, err
	}
	var admin *bool
	if err := json.Unmarshal(res.Result, &admin); err != nil || admin == nil {
		return false, fmt.Errorf("b24gosdk: %s: expected a boolean in result", method)
	}
	return *admin, nil
}

// Fields calls user.fields and returns field names mapped to their localized labels.
func (c *Client) Fields(ctx context.Context, opts ...b24.CallOption) (map[string]string, error) {
	const method = "user.fields"
	res, err := c.call(ctx, method, nil, opts...)
	if err != nil {
		return nil, err
	}
	var fields map[string]*string
	if err := decodeObject(method, res.Result, &fields); err != nil {
		return nil, err
	}
	labels := make(map[string]string, len(fields))
	for key, label := range fields {
		if label == nil {
			return nil, fmt.Errorf("b24gosdk: %s: expected a string field label", method)
		}
		labels[key] = *label
	}
	return labels, nil
}

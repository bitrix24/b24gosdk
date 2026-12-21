package crm

import (
	"context"

	b24 "github.com/bitrix24/b24gosdk"
)

// DealDelete deletes a deal using crm.deal.delete on REST 3.0
// and returns the server's success flag.
func (c *Client) DealDelete(ctx context.Context, id b24.ID, opts ...b24.CallOption) (bool, error) {
	return c.callBool(ctx, "crm.deal.delete", b24.Params{"id": id}, opts...)
}

// ContactDelete deletes a contact using crm.contact.delete on REST 3.0
// and returns the server's success flag.
func (c *Client) ContactDelete(ctx context.Context, id b24.ID, opts ...b24.CallOption) (bool, error) {
	return c.callBool(ctx, "crm.contact.delete", b24.Params{"id": id}, opts...)
}

// CompanyDelete deletes a company using crm.company.delete on REST 3.0
// and returns the server's success flag.
func (c *Client) CompanyDelete(ctx context.Context, id b24.ID, opts ...b24.CallOption) (bool, error) {
	return c.callBool(ctx, "crm.company.delete", b24.Params{"id": id}, opts...)
}

// LeadDelete deletes a lead using crm.lead.delete on REST 3.0
// and returns the server's success flag.
func (c *Client) LeadDelete(ctx context.Context, id b24.ID, opts ...b24.CallOption) (bool, error) {
	return c.callBool(ctx, "crm.lead.delete", b24.Params{"id": id}, opts...)
}

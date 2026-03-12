package b24gosdk

import (
	"context"
	"encoding/json"
)

type BookingScope struct {
	core                   *Core
	v1Booking              *BookingV1BookingService
	v1BookingClient        *BookingV1BookingClientService
	v1BookingExternalData  *BookingV1BookingExternalDataService
	v1ClientType           *BookingV1ClientTypeService
	v1Resource             *BookingV1ResourceService
	v1ResourceSlots        *BookingV1ResourceSlotsService
	v1ResourceType         *BookingV1ResourceTypeService
	v1WaitList             *BookingV1WaitListService
	v1WaitListClient       *BookingV1WaitListClientService
	v1WaitListExternalData *BookingV1WaitListExternalDataService
}

func newBookingScope(core *Core) *BookingScope {
	s := &BookingScope{core: core}
	s.v1Booking = &BookingV1BookingService{core: core}
	s.v1BookingClient = &BookingV1BookingClientService{core: core}
	s.v1BookingExternalData = &BookingV1BookingExternalDataService{core: core}
	s.v1ClientType = &BookingV1ClientTypeService{core: core}
	s.v1Resource = &BookingV1ResourceService{core: core}
	s.v1ResourceSlots = &BookingV1ResourceSlotsService{core: core}
	s.v1ResourceType = &BookingV1ResourceTypeService{core: core}
	s.v1WaitList = &BookingV1WaitListService{core: core}
	s.v1WaitListClient = &BookingV1WaitListClientService{core: core}
	s.v1WaitListExternalData = &BookingV1WaitListExternalDataService{core: core}
	return s
}

func (s *BookingScope) V1Booking() *BookingV1BookingService {
	return s.v1Booking
}

func (s *BookingScope) V1BookingClient() *BookingV1BookingClientService {
	return s.v1BookingClient
}

func (s *BookingScope) V1BookingExternalData() *BookingV1BookingExternalDataService {
	return s.v1BookingExternalData
}

func (s *BookingScope) V1ClientType() *BookingV1ClientTypeService {
	return s.v1ClientType
}

func (s *BookingScope) V1Resource() *BookingV1ResourceService {
	return s.v1Resource
}

func (s *BookingScope) V1ResourceSlots() *BookingV1ResourceSlotsService {
	return s.v1ResourceSlots
}

func (s *BookingScope) V1ResourceType() *BookingV1ResourceTypeService {
	return s.v1ResourceType
}

func (s *BookingScope) V1WaitList() *BookingV1WaitListService {
	return s.v1WaitList
}

func (s *BookingScope) V1WaitListClient() *BookingV1WaitListClientService {
	return s.v1WaitListClient
}

func (s *BookingScope) V1WaitListExternalData() *BookingV1WaitListExternalDataService {
	return s.v1WaitListExternalData
}

type BookingV1BookingService struct {
	core *Core
}

func (s *BookingV1BookingService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.add", params)
}

func (s *BookingV1BookingService) Createfromwaitlist(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.createfromwaitlist", params)
}

func (s *BookingV1BookingService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.delete", params)
}

func (s *BookingV1BookingService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.get", params)
}

func (s *BookingV1BookingService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.list", params)
}

func (s *BookingV1BookingService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.update", params)
}

type BookingV1BookingClientService struct {
	core *Core
}

func (s *BookingV1BookingClientService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.client.list", params)
}

func (s *BookingV1BookingClientService) Set(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.client.set", params)
}

func (s *BookingV1BookingClientService) Unset(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.client.unset", params)
}

type BookingV1BookingExternalDataService struct {
	core *Core
}

func (s *BookingV1BookingExternalDataService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.externalData.list", params)
}

func (s *BookingV1BookingExternalDataService) Set(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.externalData.set", params)
}

func (s *BookingV1BookingExternalDataService) Unset(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.booking.externalData.unset", params)
}

type BookingV1ClientTypeService struct {
	core *Core
}

func (s *BookingV1ClientTypeService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.clienttype.list", params)
}

type BookingV1ResourceService struct {
	core *Core
}

func (s *BookingV1ResourceService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.add", params)
}

func (s *BookingV1ResourceService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.delete", params)
}

func (s *BookingV1ResourceService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.get", params)
}

func (s *BookingV1ResourceService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.list", params)
}

func (s *BookingV1ResourceService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.update", params)
}

type BookingV1ResourceSlotsService struct {
	core *Core
}

func (s *BookingV1ResourceSlotsService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.slots.list", params)
}

func (s *BookingV1ResourceSlotsService) Set(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.slots.set", params)
}

func (s *BookingV1ResourceSlotsService) Unset(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resource.slots.unset", params)
}

type BookingV1ResourceTypeService struct {
	core *Core
}

func (s *BookingV1ResourceTypeService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resourceType.add", params)
}

func (s *BookingV1ResourceTypeService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resourceType.delete", params)
}

func (s *BookingV1ResourceTypeService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resourceType.get", params)
}

func (s *BookingV1ResourceTypeService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resourceType.list", params)
}

func (s *BookingV1ResourceTypeService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.resourceType.update", params)
}

type BookingV1WaitListService struct {
	core *Core
}

func (s *BookingV1WaitListService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.add", params)
}

func (s *BookingV1WaitListService) Createfrombooking(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.createfrombooking", params)
}

func (s *BookingV1WaitListService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.delete", params)
}

func (s *BookingV1WaitListService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.get", params)
}

func (s *BookingV1WaitListService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.list", params)
}

func (s *BookingV1WaitListService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.update", params)
}

type BookingV1WaitListClientService struct {
	core *Core
}

func (s *BookingV1WaitListClientService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.client.list", params)
}

func (s *BookingV1WaitListClientService) Set(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.client.set", params)
}

func (s *BookingV1WaitListClientService) Unset(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.client.unset", params)
}

type BookingV1WaitListExternalDataService struct {
	core *Core
}

func (s *BookingV1WaitListExternalDataService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitList.externalData.list", params)
}

func (s *BookingV1WaitListExternalDataService) Set(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.externalData.set", params)
}

func (s *BookingV1WaitListExternalDataService) Unset(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "booking.v1.waitlist.externalData.unset", params)
}

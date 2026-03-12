package b24gosdk

import (
	"context"
	"encoding/json"
)

type CalendarScope struct {
	core            *Core
	accessibility   *CalendarAccessibilityService
	event           *CalendarEventService
	eventGet        *CalendarEventGetService
	meetingStatus   *CalendarMeetingStatusService
	resource        *CalendarResourceService
	resourceBooking *CalendarResourceBookingService
	section         *CalendarSectionService
	settings        *CalendarSettingsService
	userSettings    *CalendarUserSettingsService
}

func newCalendarScope(core *Core) *CalendarScope {
	s := &CalendarScope{core: core}
	s.accessibility = &CalendarAccessibilityService{core: core}
	s.event = &CalendarEventService{core: core}
	s.eventGet = &CalendarEventGetService{core: core}
	s.meetingStatus = &CalendarMeetingStatusService{core: core}
	s.resource = &CalendarResourceService{core: core}
	s.resourceBooking = &CalendarResourceBookingService{core: core}
	s.section = &CalendarSectionService{core: core}
	s.settings = &CalendarSettingsService{core: core}
	s.userSettings = &CalendarUserSettingsService{core: core}
	return s
}

func (s *CalendarScope) Accessibility() *CalendarAccessibilityService {
	return s.accessibility
}

func (s *CalendarScope) Event() *CalendarEventService {
	return s.event
}

func (s *CalendarScope) EventGet() *CalendarEventGetService {
	return s.eventGet
}

func (s *CalendarScope) MeetingStatus() *CalendarMeetingStatusService {
	return s.meetingStatus
}

func (s *CalendarScope) Resource() *CalendarResourceService {
	return s.resource
}

func (s *CalendarScope) ResourceBooking() *CalendarResourceBookingService {
	return s.resourceBooking
}

func (s *CalendarScope) Section() *CalendarSectionService {
	return s.section
}

func (s *CalendarScope) Settings() *CalendarSettingsService {
	return s.settings
}

func (s *CalendarScope) UserSettings() *CalendarUserSettingsService {
	return s.userSettings
}

type CalendarAccessibilityService struct {
	core *Core
}

func (s *CalendarAccessibilityService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.accessibility.get", params)
}

type CalendarEventService struct {
	core *Core
}

func (s *CalendarEventService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.event.add", params)
}

func (s *CalendarEventService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.event.delete", params)
}

func (s *CalendarEventService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.event.get", params)
}

func (s *CalendarEventService) GetByID(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.event.getbyid", params)
}

func (s *CalendarEventService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.event.update", params)
}

type CalendarEventGetService struct {
	core *Core
}

func (s *CalendarEventGetService) Nearest(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.event.get.nearest", params)
}

type CalendarMeetingStatusService struct {
	core *Core
}

func (s *CalendarMeetingStatusService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.meeting.status.get", params)
}

func (s *CalendarMeetingStatusService) Set(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.meeting.status.set", params)
}

type CalendarResourceService struct {
	core *Core
}

func (s *CalendarResourceService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.resource.add", params)
}

func (s *CalendarResourceService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.resource.delete", params)
}

func (s *CalendarResourceService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.resource.list", params)
}

func (s *CalendarResourceService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.resource.update", params)
}

type CalendarResourceBookingService struct {
	core *Core
}

func (s *CalendarResourceBookingService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.resource.booking.list", params)
}

type CalendarSectionService struct {
	core *Core
}

func (s *CalendarSectionService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.section.add", params)
}

func (s *CalendarSectionService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.section.delete", params)
}

func (s *CalendarSectionService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.section.get", params)
}

func (s *CalendarSectionService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.section.update", params)
}

type CalendarSettingsService struct {
	core *Core
}

func (s *CalendarSettingsService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.settings.get", params)
}

type CalendarUserSettingsService struct {
	core *Core
}

func (s *CalendarUserSettingsService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.user.settings.get", params)
}

func (s *CalendarUserSettingsService) Set(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "calendar.user.settings.set", params)
}

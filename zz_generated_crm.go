package b24gosdk

import (
	"context"
	"encoding/json"
)

type CRMScope struct {
	core              *Core
	automatedSolution *CRMAutomatedSolutionService
	automation        *CRMAutomationService
	automationTrigger *CRMAutomationTriggerService
	callList          *CRMCallListService
	callListItems     *CRMCallListItemsService
	contact           *CRMContactService
	deal              *CRMDealService
	enum              *CRMEnumService
	enumSettings      *CRMEnumSettingsService
	lead              *CRMLeadService
	multiField        *CRMMultiFieldService
	settingsMode      *CRMSettingsModeService
}

func newCRMScope(core *Core) *CRMScope {
	s := &CRMScope{core: core}
	s.automatedSolution = &CRMAutomatedSolutionService{core: core}
	s.automation = &CRMAutomationService{core: core}
	s.automationTrigger = &CRMAutomationTriggerService{core: core}
	s.callList = &CRMCallListService{core: core}
	s.callListItems = &CRMCallListItemsService{core: core}
	s.contact = &CRMContactService{core: core}
	s.deal = &CRMDealService{core: core}
	s.enum = &CRMEnumService{core: core}
	s.enumSettings = &CRMEnumSettingsService{core: core}
	s.lead = &CRMLeadService{core: core}
	s.multiField = &CRMMultiFieldService{core: core}
	s.settingsMode = &CRMSettingsModeService{core: core}
	return s
}

func (s *CRMScope) AutomatedSolution() *CRMAutomatedSolutionService {
	return s.automatedSolution
}

func (s *CRMScope) Automation() *CRMAutomationService {
	return s.automation
}

func (s *CRMScope) AutomationTrigger() *CRMAutomationTriggerService {
	return s.automationTrigger
}

func (s *CRMScope) CallList() *CRMCallListService {
	return s.callList
}

func (s *CRMScope) CallListItems() *CRMCallListItemsService {
	return s.callListItems
}

func (s *CRMScope) Contact() *CRMContactService {
	return s.contact
}

func (s *CRMScope) Deal() *CRMDealService {
	return s.deal
}

func (s *CRMScope) Enum() *CRMEnumService {
	return s.enum
}

func (s *CRMScope) EnumSettings() *CRMEnumSettingsService {
	return s.enumSettings
}

func (s *CRMScope) Lead() *CRMLeadService {
	return s.lead
}

func (s *CRMScope) MultiField() *CRMMultiFieldService {
	return s.multiField
}

func (s *CRMScope) SettingsMode() *CRMSettingsModeService {
	return s.settingsMode
}

type CRMAutomatedSolutionService struct {
	core *Core
}

func (s *CRMAutomatedSolutionService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automatedsolution.add", params)
}

func (s *CRMAutomatedSolutionService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automatedsolution.delete", params)
}

func (s *CRMAutomatedSolutionService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automatedsolution.fields", params)
}

func (s *CRMAutomatedSolutionService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automatedsolution.get", params)
}

func (s *CRMAutomatedSolutionService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automatedsolution.list", params)
}

func (s *CRMAutomatedSolutionService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automatedsolution.update", params)
}

type CRMAutomationService struct {
	core *Core
}

func (s *CRMAutomationService) Trigger(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automation.trigger", params)
}

type CRMAutomationTriggerService struct {
	core *Core
}

func (s *CRMAutomationTriggerService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automation.trigger.add", params)
}

func (s *CRMAutomationTriggerService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automation.trigger.delete", params)
}

func (s *CRMAutomationTriggerService) Execute(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automation.trigger.execute", params)
}

func (s *CRMAutomationTriggerService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.automation.trigger.list", params)
}

type CRMCallListService struct {
	core *Core
}

func (s *CRMCallListService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.calllist.add", params)
}

func (s *CRMCallListService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.calllist.get", params)
}

func (s *CRMCallListService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.calllist.list", params)
}

func (s *CRMCallListService) StatusList(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.calllist.statuslist", params)
}

func (s *CRMCallListService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.calllist.update", params)
}

type CRMCallListItemsService struct {
	core *Core
}

func (s *CRMCallListItemsService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.calllist.items.get", params)
}

type CRMContactService struct {
	core *Core
}

func (s *CRMContactService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.contact.add", params)
}

func (s *CRMContactService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.contact.delete", params)
}

type CRMDealService struct {
	core *Core
}

func (s *CRMDealService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.deal.add", params)
}

func (s *CRMDealService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.deal.delete", params)
}

type CRMEnumService struct {
	core *Core
}

func (s *CRMEnumService) ActivityDirection(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.activitydirection", params)
}

func (s *CRMEnumService) ActivityNotifyType(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.activitynotifytype", params)
}

func (s *CRMEnumService) ActivityPriority(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.activitypriority", params)
}

func (s *CRMEnumService) ActivityStatus(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.activitystatus", params)
}

func (s *CRMEnumService) ActivityType(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.activitytype", params)
}

func (s *CRMEnumService) AddressType(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.addresstype", params)
}

func (s *CRMEnumService) ContentType(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.contenttype", params)
}

func (s *CRMEnumService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.fields", params)
}

func (s *CRMEnumService) GetOrderOwnerTypes(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.getorderownertypes", params)
}

func (s *CRMEnumService) OwnerType(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.ownertype", params)
}

type CRMEnumSettingsService struct {
	core *Core
}

func (s *CRMEnumSettingsService) Mode(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.enum.settings.mode", params)
}

type CRMLeadService struct {
	core *Core
}

func (s *CRMLeadService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.lead.add", params)
}

func (s *CRMLeadService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.lead.delete", params)
}

type CRMMultiFieldService struct {
	core *Core
}

func (s *CRMMultiFieldService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.multifield.fields", params)
}

type CRMSettingsModeService struct {
	core *Core
}

func (s *CRMSettingsModeService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "crm.settings.mode.get", params)
}

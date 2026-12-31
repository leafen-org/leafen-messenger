package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// directoryValues puts in a profile's fields what the company's directory
// sends of the person over SCIM (the server's /scim/v2, its enterprise
// attributes, userType, phoneNumbers and emails), for the organization's
// fields the directory fills and that are on: their manager — the messenger's
// person of that account —, their organization, department, division, cost
// center and employee number, what kind of employee they are, their work and
// mobile phones and another address of theirs. Of someone who was never one
// of the organization's — met in a shared channel, or asked after by their ID
// in an organization of one's own — it says nothing, and nor does it to
// another server.
func (w *web) directoryValues(ctx context.Context, me caller, person store.Person, values map[string]store.ProfileValue) error {
	if person.AccountID == "" || w.checks.Accounts == nil || me.remote != "" {
		return nil
	}
	fields, err := me.data.ProfileFields(ctx, me.workspace.Org)
	if err != nil {
		return err
	}
	filled := []store.ProfileField{}
	for _, one := range fields {
		if one.Source == "scim" && !one.Hidden {
			filled = append(filled, one)
		}
	}
	if len(filled) == 0 {
		return nil
	}
	if theirs, err := me.data.EverInOrg(ctx, me.workspace.Org, person.PK); err != nil || !theirs {
		return err
	}
	accounts, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{person.AccountID}})
	if err != nil || len(accounts) == 0 {
		return err
	}
	said := directorySays(accounts[0].Place)
	for _, one := range filled {
		if value := said[one.Attribute]; value != "" {
			values[one.ID] = store.ProfileValue{Value: value}
		}
	}
	return nil
}

// directorySays is what a person's place in the company says, by the
// directory's names for it.
func directorySays(place account.Place) map[string]string {
	said := map[string]string{"organization": place.Organization, "department": place.Department, "division": place.Division,
		"costCenter": place.CostCenter, "employeeNumber": place.EmployeeNumber, "userType": place.UserType,
		"emails": place.AlternateEmail, "phoneNumbers.work": place.WorkPhone, "phoneNumbers.mobile": place.MobilePhone}
	if place.Manager != "" {
		said["manager"] = "U" + strings.ToUpper(place.Manager)
	}
	return said
}

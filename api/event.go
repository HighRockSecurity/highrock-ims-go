//
// See the file COPYRIGHT for copyright information.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//

package api

import (
	"cmp"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/burningmantech/ranger-ims-go/directory"
	imsjson "github.com/burningmantech/ranger-ims-go/json"
	"github.com/burningmantech/ranger-ims-go/lib/authz"
	"github.com/burningmantech/ranger-ims-go/lib/conv"
	"github.com/burningmantech/ranger-ims-go/lib/herr"
	"github.com/burningmantech/ranger-ims-go/store"
	"github.com/burningmantech/ranger-ims-go/store/imsdb"
)

type GetEvents struct {
	imsDBQ            *store.DBQ
	userStore         *directory.UserStore
	imsAdmins         []string
	cacheControlShort time.Duration
}

func (action GetEvents) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	resp, errHTTP := action.getEvents(req)
	if errHTTP != nil {
		errHTTP.From("[getEvents]").WriteResponse(w)
		return
	}
	w.Header().Set("Cache-Control", fmt.Sprintf(
		"max-age=%v, private", action.cacheControlShort.Milliseconds()/1000))
	mustWriteJSON(w, req, resp)
}
func (action GetEvents) getEvents(req *http.Request) (imsjson.Events, *herr.HTTPError) {
	var empty imsjson.Events
	jwt, globalPermissions, errHTTP := getGlobalPermissions(req, action.imsDBQ, action.userStore, action.imsAdmins)
	if errHTTP != nil {
		return empty, errHTTP.From("[getGlobalPermissions]")
	}
	// This is the first level of authorization. Per-event filtering is done farther down.
	if globalPermissions&authz.GlobalListEvents == 0 {
		return empty, herr.Forbidden("The requestor does not have GlobalListEvents permission", nil)
	}
	err := req.ParseForm()
	if err != nil {
		return nil, herr.BadRequest("Failed to parse form", err)
	}
	excludeGroups := !strings.EqualFold(req.Form.Get("include_groups"), "true")

	allEvents, err := action.imsDBQ.Events(req.Context(), action.imsDBQ)
	if err != nil {
		return nil, herr.InternalServerError("Failed to get events", err).From("[Events]")
	}
	permsByEvent, errHTTP := permissionsByEvent(req.Context(), jwt, action.imsDBQ, action.userStore, action.imsAdmins)
	if errHTTP != nil {
		return empty, errHTTP.From("[permissionsByEvent]")
	}

	var authorizedEvents []imsdb.EventsRow
	for _, eve := range allEvents {
		if eve.Event.IsGroup && excludeGroups {
			continue
		}
		if permsByEvent[eve.Event.ID]&authz.EventReadEventName != 0 || globalPermissions&authz.GlobalAdministrateEvents != 0 {
			authorizedEvents = append(authorizedEvents, eve)
		}
	}
	resp := make(imsjson.Events, 0, len(authorizedEvents))
	for _, eve := range authorizedEvents {
		resp = append(resp, imsjson.Event{
			ID:          eve.Event.ID,
			Name:        &eve.Event.Name,
			IsGroup:     &eve.Event.IsGroup,
			ParentGroup: conv.SqlToInt32(eve.Event.ParentGroup),
			MapURL:      conv.SqlToString(eve.Event.MapUrl),
		})
	}

	slices.SortFunc(resp, func(a, b imsjson.Event) int {
		return cmp.Compare(a.ID, b.ID)
	})

	return resp, nil
}

// Require basic cleanliness for EventName, since it's used in IMS URLs
// and in filesystem directory paths.
var allowedEventNames = regexp.MustCompile(`^[\w-]+$`)

// validateEventName checks that a proposed event name is non-nil and matches
// allowedEventNames, returning a ready-to-write *herr.HTTPError if not. It's
// shared between CreateEvent (where the name is required) and UpdateEvent
// (where it's only checked when the client is actually changing it).
func validateEventName(name *string) *herr.HTTPError {
	if name == nil || !allowedEventNames.MatchString(*name) {
		return herr.BadRequest("Event names must match the pattern "+allowedEventNames.String(), fmt.Errorf("invalid event name: '%v'", name))
	}
	return nil
}

type CreateEvent struct {
	imsDBQ    *store.DBQ
	userStore *directory.UserStore
	imsAdmins []string
}

func (action CreateEvent) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	newID, errHTTP := action.createEvent(req)
	if errHTTP != nil {
		errHTTP.From("[createEvent]").WriteResponse(w)
		return
	}
	w.Header().Set("IMS-Event-ID", strconv.Itoa(int(newID)))
	herr.WriteNoContentResponse(w, "Success")
}

// createEvent makes a brand-new Event. It never looks at the ID field of the
// request body; the new event's ID is assigned by the database.
func (action CreateEvent) createEvent(req *http.Request) (newEventID int32, errHTTP *herr.HTTPError) {
	_, globalPermissions, errHTTP := getGlobalPermissions(req, action.imsDBQ, action.userStore, action.imsAdmins)
	if errHTTP != nil {
		return 0, errHTTP.From("[getGlobalPermissions]")
	}
	if globalPermissions&authz.GlobalAdministrateEvents == 0 {
		return 0, herr.Forbidden("The requestor does not have GlobalAdministrateEvents permission", nil)
	}
	err := req.ParseForm()
	if err != nil {
		return 0, herr.BadRequest("Failed to parse HTTP form", err)
	}
	createRequest, errHTTP := readBodyAs[imsjson.Event](req)
	if errHTTP != nil {
		return 0, errHTTP.From("[readBodyAs]")
	}

	if errHTTP = validateEventName(createRequest.Name); errHTTP != nil {
		return 0, errHTTP
	}
	createParams := imsdb.CreateEventParams{
		Name: *createRequest.Name,
	}
	id, err := action.imsDBQ.CreateEvent(req.Context(), action.imsDBQ, createParams)
	if err != nil {
		return 0, herr.InternalServerError("Failed to create event", err).From("[CreateEvent]")
	}
	// #nosec G706 // log injection
	slog.Info("Created event", "eventName", *createRequest.Name, "id", id)

	return conv.MustInt32(id), nil
}

type UpdateEvent struct {
	imsDBQ    *store.DBQ
	userStore *directory.UserStore
	imsAdmins []string
}

func (action UpdateEvent) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	errHTTP := action.updateEvent(req)
	if errHTTP != nil {
		errHTTP.From("[updateEvent]").WriteResponse(w)
		return
	}
	herr.WriteNoContentResponse(w, "Success")
}

// updateEvent applies a partial update to an existing Event, resolved by
// name from the URL path (not by ID in the request body). Each field is only
// changed if the client actually provided it.
func (action UpdateEvent) updateEvent(req *http.Request) *herr.HTTPError {
	_, globalPermissions, errHTTP := getGlobalPermissions(req, action.imsDBQ, action.userStore, action.imsAdmins)
	if errHTTP != nil {
		return errHTTP.From("[getGlobalPermissions]")
	}
	if globalPermissions&authz.GlobalAdministrateEvents == 0 {
		return herr.Forbidden("The requestor does not have GlobalAdministrateEvents permission", nil)
	}
	err := req.ParseForm()
	if err != nil {
		return herr.BadRequest("Failed to parse HTTP form", err)
	}
	existingEvent, errHTTP := getEvent(req, req.PathValue("eventName"), action.imsDBQ)
	if errHTTP != nil {
		return errHTTP.From("[getEvent]")
	}
	editRequest, errHTTP := readBodyAs[imsjson.Event](req)
	if errHTTP != nil {
		return errHTTP.From("[readBodyAs]")
	}

	updateParams := imsdb.UpdateEventParams{
		ID:          existingEvent.ID,
		Name:        existingEvent.Name,
		IsGroup:     existingEvent.IsGroup,
		ParentGroup: existingEvent.ParentGroup,
		MapUrl:      existingEvent.MapUrl,
	}

	if editRequest.Name != nil {
		if errHTTP = validateEventName(editRequest.Name); errHTTP != nil {
			return errHTTP
		}
		updateParams.Name = *editRequest.Name
	}
	if editRequest.IsGroup != nil {
		updateParams.IsGroup = *editRequest.IsGroup
	}
	if editRequest.ParentGroup != nil {
		if *editRequest.ParentGroup == existingEvent.ID {
			return herr.BadRequest("Event parent group cannot be the same as the event itself", nil)
		}
		if *editRequest.ParentGroup > 0 {
			targetParentGroup, err := action.imsDBQ.Event(req.Context(), action.imsDBQ, *editRequest.ParentGroup)
			if err != nil {
				return herr.InternalServerError("Failed to fetch parent group", err).From("[Event]")
			}
			if !targetParentGroup.Event.IsGroup {
				return herr.BadRequest("Event parent must be an event group", nil)
			}
			updateParams.ParentGroup = sql.NullInt32{Int32: *editRequest.ParentGroup, Valid: true}
		} else {
			updateParams.ParentGroup = sql.NullInt32{}
		}
	}
	if updateParams.IsGroup && updateParams.ParentGroup.Valid {
		return herr.BadRequest("An event group cannot have a parent event group", nil)
	}
	if editRequest.MapURL != nil {
		if updateParams.IsGroup && *editRequest.MapURL != "" {
			return herr.BadRequest("An event group cannot have a map URL", nil)
		}
		updateParams.MapUrl = conv.StringToSql(editRequest.MapURL, 1024)
	}

	err = action.imsDBQ.UpdateEvent(req.Context(), action.imsDBQ, updateParams)
	if err != nil {
		return herr.InternalServerError("Failed to update event", err).From("[UpdateEvent]")
	}

	return nil
}

type GetEvent struct {
	imsDBQ    *store.DBQ
	userStore *directory.UserStore
	imsAdmins []string
}

func (action GetEvent) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	resp, errHTTP := action.getEvent(req)
	if errHTTP != nil {
		errHTTP.From("[getEvent]").WriteResponse(w)
		return
	}
	mustWriteJSON(w, req, resp)
}

// getEvent resolves a single Event by name from the URL path, enforcing the
// same read-permission logic as GetEvents: the requestor must have
// GlobalListEvents generally, and must also either be a GlobalAdministrateEvents
// admin or have EventReadEventName on this specific event (directly or via a
// parent group). Both "doesn't exist" and "not authorized to see it" are
// reported as 404, to avoid leaking event existence to unauthorized users.
func (action GetEvent) getEvent(req *http.Request) (imsjson.Event, *herr.HTTPError) {
	var empty imsjson.Event
	jwtCtx, globalPermissions, errHTTP := getGlobalPermissions(req, action.imsDBQ, action.userStore, action.imsAdmins)
	if errHTTP != nil {
		return empty, errHTTP.From("[getGlobalPermissions]")
	}
	if globalPermissions&authz.GlobalListEvents == 0 {
		return empty, herr.Forbidden("The requestor does not have GlobalListEvents permission", nil)
	}
	event, errHTTP := getEvent(req, req.PathValue("eventName"), action.imsDBQ)
	if errHTTP != nil {
		return empty, errHTTP.From("[getEvent]")
	}
	permsByEvent, errHTTP := permissionsByEvent(req.Context(), jwtCtx, action.imsDBQ, action.userStore, action.imsAdmins)
	if errHTTP != nil {
		return empty, errHTTP.From("[permissionsByEvent]")
	}
	if permsByEvent[event.ID]&authz.EventReadEventName == 0 && globalPermissions&authz.GlobalAdministrateEvents == 0 {
		return empty, herr.NotFound("Event not found", nil)
	}

	return imsjson.Event{
		ID:          event.ID,
		Name:        &event.Name,
		IsGroup:     &event.IsGroup,
		ParentGroup: conv.SqlToInt32(event.ParentGroup),
		MapURL:      conv.SqlToString(event.MapUrl),
	}, nil
}

type DeleteEvent struct {
	imsDBQ               *store.DBQ
	userStore            *directory.UserStore
	imsAdmins            []string
	eventDeletionEnabled bool
}

func (action DeleteEvent) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	errHTTP := action.deleteEvent(req)
	if errHTTP != nil {
		errHTTP.From("[deleteEvent]").WriteResponse(w)
		return
	}
	herr.WriteNoContentResponse(w, "Success")
}

// deleteEvent deletes an Event and all rows associated with it: incidents,
// field reports, visits, report entries, places, and access rules. Any child
// events of a deleted event group are detached from the group, not deleted.
func (action DeleteEvent) deleteEvent(req *http.Request) *herr.HTTPError {
	_, globalPermissions, errHTTP := getGlobalPermissions(req, action.imsDBQ, action.userStore, action.imsAdmins)
	if errHTTP != nil {
		return errHTTP.From("[getGlobalPermissions]")
	}
	if globalPermissions&authz.GlobalAdministrateEvents == 0 {
		return herr.Forbidden("The requestor does not have GlobalAdministrateEvents permission", nil)
	}
	if !action.eventDeletionEnabled {
		return herr.Forbidden("Event deletion is disabled on this server. "+
			"It can be enabled by setting IMS_EVENT_DELETION_ENABLED=true", nil)
	}
	event, errHTTP := getEvent(req, req.PathValue("eventName"), action.imsDBQ)
	if errHTTP != nil {
		return errHTTP.From("[getEvent]")
	}

	ctx := req.Context()
	txn, err := action.imsDBQ.BeginTx(ctx, nil)
	if err != nil {
		return herr.InternalServerError("Failed to begin transaction", err).From("[BeginTx]")
	}
	defer rollback(txn)

	// These deletions are ordered so that no row is deleted before the rows
	// holding foreign keys to it.
	reportEntryIDs, err := action.imsDBQ.EventReportEntryIDs(ctx, txn, imsdb.EventReportEntryIDsParams{EventID: event.ID})
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[EventReportEntryIDs]")
	}
	err = action.imsDBQ.DeleteEventIncidentReportEntries(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventIncidentReportEntries]")
	}
	err = action.imsDBQ.DeleteEventFieldReportReportEntries(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventFieldReportReportEntries]")
	}
	err = action.imsDBQ.DeleteEventVisitReportEntries(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventVisitReportEntries]")
	}
	if len(reportEntryIDs) > 0 {
		err = action.imsDBQ.DeleteReportEntries(ctx, txn, reportEntryIDs)
		if err != nil {
			return herr.InternalServerError("Failed to delete event", err).From("[DeleteReportEntries]")
		}
	}
	err = action.imsDBQ.DeleteEventIncidentRangers(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventIncidentRangers]")
	}
	err = action.imsDBQ.DeleteEventIncidentIncidentTypes(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventIncidentIncidentTypes]")
	}
	err = action.imsDBQ.DeleteEventLinkedIncidents(ctx, txn, imsdb.DeleteEventLinkedIncidentsParams{EventID: event.ID})
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventLinkedIncidents]")
	}
	err = action.imsDBQ.DeleteEventVisitRangers(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventVisitRangers]")
	}
	err = action.imsDBQ.DeleteEventVisits(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventVisits]")
	}
	err = action.imsDBQ.DeleteEventFieldReports(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventFieldReports]")
	}
	err = action.imsDBQ.DeleteEventIncidents(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventIncidents]")
	}
	err = action.imsDBQ.DeleteEventAccessAll(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventAccessAll]")
	}
	err = action.imsDBQ.DeleteEventPlaces(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEventPlaces]")
	}
	err = action.imsDBQ.DetachChildrenFromEventGroup(ctx, txn, sql.NullInt32{Int32: event.ID, Valid: true})
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DetachChildrenFromEventGroup]")
	}
	err = action.imsDBQ.DeleteEvent(ctx, txn, event.ID)
	if err != nil {
		return herr.InternalServerError("Failed to delete event", err).From("[DeleteEvent]")
	}
	err = txn.Commit()
	if err != nil {
		return herr.InternalServerError("Failed to commit transaction", err).From("[Commit]")
	}

	// #nosec G706 // log injection
	slog.Info("Deleted event", "eventName", event.Name, "id", event.ID)
	return nil
}

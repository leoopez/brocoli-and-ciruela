package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

const maxGoldMessageLen = 500

// errorCase maps a store error to the response a client gets.
type errorCase struct {
	err    error
	status int
	code   string
}

// writeStoreError answers with the first case err matches, or a 500. It
// returns false when err is nil, so the caller writes its own success.
func (s *server) writeStoreError(w http.ResponseWriter, r *http.Request, err error, cases []errorCase) bool {
	if err == nil {
		return false
	}
	for _, c := range cases {
		if errors.Is(err, c.err) {
			writeError(w, c.status, c.code, c.err.Error())
			return true
		}
	}
	s.internalError(w, r, err)
	return true
}

// --- friends ---

var friendErrors = []errorCase{
	{store.ErrMemberNotFound, http.StatusNotFound, "member_not_found"},
	{store.ErrPersonNotFound, http.StatusNotFound, "member_not_found"},
	{store.ErrFriendNotFound, http.StatusNotFound, "friend_not_found"},
	{store.ErrFriendSelf, http.StatusUnprocessableEntity, "cannot_friend_self"},
	{store.ErrAlreadyFriends, http.StatusConflict, "already_friends"},
	{store.ErrAlreadyAsked, http.StatusConflict, "already_asked"},
	{store.ErrNotYourToAccept, http.StatusConflict, "not_yours_to_accept"},
}

func (s *server) listFriends(w http.ResponseWriter, r *http.Request) {
	friends, err := s.store.ListFriends(r.Context(), sessionFrom(r.Context()).user.ID)
	if !s.writeStoreError(w, r, err, nil) {
		writeJSON(w, http.StatusOK, list(friends))
	}
}

// addFriend handles POST /v1/friends {"email"} or {"user_id"}: a friend
// request, or the answer to theirs. user_id is for members found nearby.
func (s *server) addFriend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email  string `json:"email"`
		UserID string `json:"user_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Email, req.UserID = strings.TrimSpace(req.Email), strings.TrimSpace(req.UserID)
	var err error
	switch {
	case req.Email != "" && req.UserID != "":
		err = errors.New("send email or user_id, not both")
	case req.UserID != "":
		err = checkID("user_id", req.UserID, true)
	default:
		err = errors.Join(cleanText("email", &req.Email, 1, maxEmailLen), checkOptionalEmail("email", req.Email))
	}
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	userID := sessionFrom(r.Context()).user.ID
	var friend store.Friend
	if req.UserID != "" {
		friend, err = s.store.AddFriendByID(r.Context(), userID, req.UserID)
	} else {
		friend, err = s.store.AddFriend(r.Context(), userID, req.Email)
	}
	if !s.writeStoreError(w, r, err, friendErrors) {
		writeJSON(w, http.StatusCreated, friend)
	}
}

func (s *server) acceptFriend(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	if err := checkID("user_id", userID, true); err != nil {
		writeInvalidBody(w, err)
		return
	}
	friend, err := s.store.AcceptFriend(r.Context(), sessionFrom(r.Context()).user.ID, userID)
	if !s.writeStoreError(w, r, err, friendErrors) {
		writeJSON(w, http.StatusOK, friend)
	}
}

func (s *server) removeFriend(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	if err := checkID("user_id", userID, true); err != nil {
		writeInvalidBody(w, err)
		return
	}
	err := s.store.RemoveFriend(r.Context(), sessionFrom(r.Context()).user.ID, userID)
	if !s.writeStoreError(w, r, err, friendErrors) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// --- people nearby ---

const maxNameSearchLen = 80

// nearbyPeople handles GET /v1/people/nearby?lat=&lng=[&q=][&radius_m=][&limit=]:
// discoverable members around a point, with a rough distance only.
func (s *server) nearbyPeople(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	near, err := parseNearbyQuery(v)
	name := v.Get("q")
	if err = errors.Join(err, cleanText("q", &name, 0, maxNameSearchLen)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", oneLine(err))
		return
	}
	people, err := s.store.NearbyMembers(r.Context(), sessionFrom(r.Context()).user.ID,
		store.PeopleQuery{NearbyQuery: near, Name: name})
	if !s.writeStoreError(w, r, err, nil) {
		writeJSON(w, http.StatusOK, list(people))
	}
}

// setDiscoverable handles PUT /v1/me/discoverable {"discoverable": bool}.
func (s *server) setDiscoverable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Discoverable *bool `json:"discoverable"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Discoverable == nil {
		writeInvalidBody(w, errors.New("discoverable is required and must be true or false"))
		return
	}
	user, err := s.store.SetDiscoverable(r.Context(), sessionFrom(r.Context()).user.ID, *req.Discoverable)
	if !s.writeStoreError(w, r, err, nil) {
		writeJSON(w, http.StatusOK, map[string]store.User{"user": user})
	}
}

// --- gold members ---

var goldErrors = []errorCase{
	{store.ErrAssociationNotFound, http.StatusNotFound, "association_not_found"},
	{store.ErrGoldNotFound, http.StatusNotFound, "gold_membership_not_found"},
	{store.ErrAlreadyGold, http.StatusConflict, "already_gold"},
	{store.ErrAlreadyApplied, http.StatusConflict, "already_applied"},
	{store.ErrGoldTransition, http.StatusConflict, "invalid_transition"},
	{store.ErrNotVerified, http.StatusForbidden, "not_verified"},
}

func (s *server) myGoldMemberships(w http.ResponseWriter, r *http.Request) {
	memberships, err := s.store.MyGoldMemberships(r.Context(), sessionFrom(r.Context()).user.ID)
	if !s.writeStoreError(w, r, err, nil) {
		writeJSON(w, http.StatusOK, list(memberships))
	}
}

// applyForGold handles POST /v1/associations/{id}/gold-membership {"message"}.
func (s *server) applyForGold(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Message string `json:"message"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := errors.Join(checkID("id", id, true), cleanText("message", &req.Message, 0, maxGoldMessageLen)); err != nil {
		writeInvalidBody(w, err)
		return
	}
	g, err := s.store.ApplyForGold(r.Context(), sessionFrom(r.Context()).user.ID, id, req.Message)
	if !s.writeStoreError(w, r, err, goldErrors) {
		writeJSON(w, http.StatusCreated, g)
	}
}

// leaveGold handles DELETE /v1/associations/{id}/gold-membership.
func (s *server) leaveGold(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := checkID("id", id, true); err != nil {
		writeInvalidBody(w, err)
		return
	}
	err := s.store.LeaveGold(r.Context(), sessionFrom(r.Context()).user.ID, id)
	if !s.writeStoreError(w, r, err, goldErrors) {
		w.WriteHeader(http.StatusNoContent)
	}
}

var goldStatuses = []string{store.GoldPending, store.GoldActive, store.GoldDeclined}

// goldMembers handles GET /v1/associations/mine/gold-members[?status=][&limit=].
func (s *server) goldMembers(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	status := v.Get("status")
	limit, err := intParam(v, "limit", 1, maxLimit, defaultLimit)
	if err = errors.Join(err, checkOneOf("status", status, goldStatuses, false)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", oneLine(err))
		return
	}
	members, err := s.store.GoldMembers(r.Context(), sessionFrom(r.Context()).user.ID, status, limit)
	if !s.writeStoreError(w, r, err, nil) {
		writeJSON(w, http.StatusOK, list(members))
	}
}

// decideGold handles POST /v1/associations/mine/gold-members/{id}/decision
// {"status": "active" | "declined"}.
func (s *server) decideGold(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	err := errors.Join(checkID("id", id, true), checkOneOf("status", req.Status, []string{store.GoldActive, store.GoldDeclined}, true))
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	m, err := s.store.DecideGold(r.Context(), sessionFrom(r.Context()).user.ID, id, req.Status)
	if !s.writeStoreError(w, r, err, goldErrors) {
		writeJSON(w, http.StatusOK, m)
	}
}

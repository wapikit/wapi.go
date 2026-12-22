package manager

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Business username management. All endpoints are on the business phone number
// id: GET/POST/DELETE /<BUSINESS_PHONE_NUMBER_ID>/username and
// GET /<BUSINESS_PHONE_NUMBER_ID>/username_suggestions.

// BusinessUsernameResponse is the GET /<phone_number_id>/username result.
type BusinessUsernameResponse struct {
	Id       string `json:"id,omitempty"`
	Username string `json:"username,omitempty"`
	// Status is "approved" or "reserved". Any other value is passed through as
	// received.
	Status string            `json:"status,omitempty"`
	Error  *MessageSendError `json:"error,omitempty"`
}

// UsernameMutationResponse is the POST/DELETE username result.
type UsernameMutationResponse struct {
	// Success is set by DeleteUsername.
	Success bool `json:"success,omitempty"`
	// Status is set by SetUsername, for example "approved" or "reserved".
	Status string            `json:"status,omitempty"`
	Error  *MessageSendError `json:"error,omitempty"`
}

// UsernameOption configures a SetUsername call.
type UsernameOption func(body map[string]string)

// WithForceTransfer transfers the username to this phone number if another
// business phone number currently has it.
func WithForceTransfer() UsernameOption {
	return func(body map[string]string) {
		body["transfer_action"] = "force_transfer"
	}
}

// GetUsername fetches the current business username for the phone number id.
// Username is empty when none is set.
func (manager *PhoneNumberManager) GetUsername(phoneNumberId string) (*BusinessUsernameResponse, error) {
	apiRequest := manager.requester.NewApiRequest(strings.Join([]string{phoneNumberId, "username"}, "/"), http.MethodGet)
	response, err := apiRequest.Execute()
	if err != nil {
		return nil, err
	}
	var out BusinessUsernameResponse
	if err := json.Unmarshal([]byte(response), &out); err != nil {
		return nil, fmt.Errorf("error unmarshalling username response: %v", err)
	}
	if out.Error != nil {
		return &out, fmt.Errorf("error getting username: %s", out.Error.Message)
	}
	return &out, nil
}

// SetUsername sets (or changes) the business username for the phone number id.
func (manager *PhoneNumberManager) SetUsername(phoneNumberId, username string, opts ...UsernameOption) (*UsernameMutationResponse, error) {
	payload := map[string]string{"username": username}
	for _, opt := range opts {
		opt(payload)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("error marshalling username body: %v", err)
	}
	apiRequest := manager.requester.NewApiRequest(strings.Join([]string{phoneNumberId, "username"}, "/"), http.MethodPost)
	apiRequest.SetBody(string(body))
	return manager.executeUsernameMutation(apiRequest.Execute())
}

// DeleteUsername removes the business username for the phone number id.
func (manager *PhoneNumberManager) DeleteUsername(phoneNumberId string) (*UsernameMutationResponse, error) {
	apiRequest := manager.requester.NewApiRequest(strings.Join([]string{phoneNumberId, "username"}, "/"), http.MethodDelete)
	return manager.executeUsernameMutation(apiRequest.Execute())
}

// GetUsernameSuggestions returns the usernames suggested for the phone number
// id. The result is empty when there are none.
func (manager *PhoneNumberManager) GetUsernameSuggestions(phoneNumberId string) ([]string, error) {
	apiRequest := manager.requester.NewApiRequest(strings.Join([]string{phoneNumberId, "username_suggestions"}, "/"), http.MethodGet)
	response, err := apiRequest.Execute()
	if err != nil {
		return nil, err
	}
	var out struct {
		Data []struct {
			UsernameSuggestions []string `json:"username_suggestions"`
		} `json:"data"`
		Error *MessageSendError `json:"error,omitempty"`
	}
	if err := json.Unmarshal([]byte(response), &out); err != nil {
		return nil, fmt.Errorf("error unmarshalling username suggestions response: %v", err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("error getting username suggestions: %s", out.Error.Message)
	}
	var suggestions []string
	for _, entry := range out.Data {
		suggestions = append(suggestions, entry.UsernameSuggestions...)
	}
	return suggestions, nil
}

func (manager *PhoneNumberManager) executeUsernameMutation(response string, execErr error) (*UsernameMutationResponse, error) {
	if execErr != nil {
		return nil, execErr
	}
	var out UsernameMutationResponse
	if err := json.Unmarshal([]byte(response), &out); err != nil {
		return nil, fmt.Errorf("error unmarshalling username mutation response: %v", err)
	}
	if out.Error != nil {
		return &out, fmt.Errorf("error mutating username: %s", out.Error.Message)
	}
	return &out, nil
}

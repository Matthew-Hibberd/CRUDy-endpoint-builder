package app

import "time"

type RequestConfig struct {
	Name        string `json:"name"`
	Method      string `json:"method"`
	URL         string `json:"url"`
	Environment string `json:"environment"`
	QueryParams string `json:"query_params"`

	AuthType    string `json:"auth_type"`
	BearerToken string `json:"bearer_token"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	APIKeyName  string `json:"api_key_name"`
	APIKeyValue string `json:"api_key_value"`
	APIKeyIn    string `json:"api_key_in"`

	Headers string `json:"headers"`
	Body    string `json:"body"`
}

type Environment struct {
	Name string            `json:"name"`
	Vars map[string]string `json:"vars"`
}

type State struct {
	Requests     []RequestConfig `json:"requests"`
	Environments []Environment   `json:"environments"`
}

type ResponseData struct {
	StatusLine string
	Duration   time.Duration
	Size       int
	Headers    string
	Body       string
	Err        error
}

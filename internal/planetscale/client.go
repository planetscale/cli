package planetscale

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"

	"github.com/hashicorp/go-cleanhttp"
	"github.com/planetscale/cli/internal/dpop"
	"golang.org/x/oauth2"
)

const (
	DefaultBaseURL = "https://api.planetscale.com/"
	jsonMediaType  = "application/json"
)

// ErrorCode defines the code of an error.
type ErrorCode string

const (
	ErrInternal          ErrorCode = "internal"           // Internal error.
	ErrInvalid           ErrorCode = "invalid"            // Invalid operation, e.g wrong params
	ErrPermission        ErrorCode = "permission"         // Permission denied.
	ErrNotFound          ErrorCode = "not_found"          // Resource not found.
	ErrRetry             ErrorCode = "retry"              // Operation should be retried.
	ErrResponseMalformed ErrorCode = "response_malformed" // Response body is malformed.
)

// Client encapsulates a client that talks to the PlanetScale API
type Client struct {
	// client represents the HTTP client used for making HTTP requests.
	client *http.Client

	// UserAgent is the version of the planetscale-go library that is being used
	UserAgent string

	// headers are used to override request headers for every single HTTP request
	headers map[string]string

	// base URL for the API
	baseURL *url.URL

	AuditLogs                      AuditLogsService
	AuthAttemptExports             AuthAttemptExportsService
	AuthAttempts                   AuthAttemptsService
	ApprovalRequests               ApprovalRequestsService
	BackupPolicies                 BackupPoliciesService
	Backups                        BackupsService
	BranchInfrastructure           BranchInfrastructureService
	BranchMaintenance              BranchMaintenanceService
	D1ImportNotifications          D1ImportNotificationsService
	DatabaseBranches               DatabaseBranchesService
	Databases                      DatabasesService
	DeployRequests                 DeployRequestsService
	Events                         EventsService
	InsightsAgent                  InsightsAgentService
	Invoices                       InvoicesService
	Keyspaces                      KeyspacesService
	Logs                           LogsService
	LookupVindex                   LookupVindexService
	MaintenanceEvents              MaintenanceEventsService
	MaintenanceSchedules           MaintenanceSchedulesService
	Materialize                    MaterializeService
	Metrics                        MetricsService
	MoveTables                     MoveTablesService
	NekiAdmins                     NekiAdminsService
	NekiChanges                    NekiChangesService
	NekiExternalShards             NekiExternalShardsService
	NekiRouters                    NekiRoutersService
	NekiSidecars                   NekiSidecarsService
	NekiShardConfigurationProfiles NekiShardConfigurationProfilesService
	NekiShards                     NekiShardsService
	Organizations                  OrganizationsService
	OrganizationSSO                OrganizationSSOService
	Passwords                      PasswordsService
	PaymentMethods                 BillingPaymentMethodsService
	PaymentMethodSetups            BillingPaymentMethodSetupsService
	PlannedReparentShard           PlannedReparentShardService
	PostgresBranches               PostgresBranchesService
	PostgresBouncers               PostgresBouncersService
	PostgresCIDRs                  PostgresCIDRsService
	PostgresDedicatedReadReplicas  PostgresDedicatedReadReplicasService
	// Deprecated: use PostgresDedicatedReadReplicas.
	PostgresReadOnlyReplicas PostgresReadOnlyReplicasService
	PostgresRoles            PostgresRolesService
	PostgresSwitchovers      PostgresSwitchoversService
	PostgresVersions         PostgresVersionsService
	Processlist              ProcesslistService
	QueryInsights            QueryInsightsService
	QueryPatterns            QueryPatternsService
	ReadOnlyRegions          ReadOnlyRegionsService
	Regions                  RegionsService
	SchemaRecommendations    SchemaRecommendationService
	ServiceTokens            ServiceTokenService
	TrafficBudgets           TrafficBudgetsService
	TrafficRules             TrafficRulesService
	Users                    UsersService
	VDiff                    VDiffService
	Vtctld                   VtctldService
	OIDCTrusts               OIDCTrustsService
	Webhooks                 WebhooksService
	Workflows                WorkflowsService
}

// ListOptions are options for listing responses.
type ListOptions struct {
	URLValues *url.Values
}

type ListOption func(*ListOptions) error

// DefaultListOptions returns the default list options values.
func defaultListOptions(opts ...ListOption) *ListOptions {
	listOpts := &ListOptions{
		URLValues: &url.Values{},
	}

	for _, opt := range opts {
		err := opt(listOpts)
		if err != nil {
			panic(err)
		}
	}

	return listOpts
}

// WithStartingAfter returns a ListOption that sets the "starting_after" URL parameter.
func WithStartingAfter(startingAfter string) ListOption {
	return func(opt *ListOptions) error {
		if startingAfter != "" {
			opt.URLValues.Set("starting_after", startingAfter)
		}
		return nil
	}
}

// WithEndingBefore returns a ListOption that sets the "ending_before" URL parameter.
func WithEndingBefore(endingBefore string) ListOption {
	return func(opt *ListOptions) error {
		if endingBefore != "" {
			opt.URLValues.Set("ending_before", endingBefore)
		}
		return nil
	}
}

// WithLimit returns a ListOption that sets the "limit" URL parameter.
func WithLimit(limit int) ListOption {
	return func(opt *ListOptions) error {
		if limit > 0 {
			limitStr := strconv.Itoa(limit)
			opt.URLValues.Set("limit", limitStr)
		}
		return nil
	}
}

// WithRates returns a ListOption that sets the "rates" URL parameter.
func WithRates() ListOption {
	return func(opt *ListOptions) error {
		opt.URLValues.Set("rates", "true")
		return nil
	}
}

// WithExternal returns a ListOption that sets the "external" URL parameter.
func WithExternal() ListOption {
	return func(opt *ListOptions) error {
		opt.URLValues.Set("external", "true")
		return nil
	}
}

// WithPostgreSQL returns a ListOption that sets the "postgresql" URL parameter.
func WithPostgreSQL() ListOption {
	return func(opt *ListOptions) error {
		opt.URLValues.Set("postgresql", "true")
		return nil
	}
}

// WithNeki returns a ListOption that sets the "engine" URL parameter to neki.
func WithNeki() ListOption {
	return func(opt *ListOptions) error {
		opt.URLValues.Set("engine", "neki")
		return nil
	}
}

// WithRegion returns a ListOption sets the "region" URL parameter.
func WithRegion(region string) ListOption {
	return func(opt *ListOptions) error {
		if len(region) > 0 {
			opt.URLValues.Set("region", region)
		}
		return nil
	}
}

// WithSearch returns a ListOption that sets the "q" URL parameter.
func WithSearch(search string) ListOption {
	return func(opt *ListOptions) error {
		if search != "" {
			opt.URLValues.Set("q", search)
		}
		return nil
	}
}

// WithStatus returns a ListOption that sets the "status" URL parameter.
func WithStatus(status string) ListOption {
	return func(opt *ListOptions) error {
		if status != "" {
			opt.URLValues.Set("status", status)
		}
		return nil
	}
}

// WithPage returns a ListOption that sets the "page" URL parameter.
func WithPage(page int) ListOption {
	return func(opt *ListOptions) error {
		if page > 0 {
			pageStr := strconv.Itoa(page)
			opt.URLValues.Set("page", pageStr)
		}
		return nil
	}
}

// WithPerPage returns a ListOption that sets the "per_page" URL paramter.
func WithPerPage(perPage int) ListOption {
	return func(opt *ListOptions) error {
		if perPage > 0 {
			perPageStr := strconv.Itoa(perPage)
			opt.URLValues.Set("per_page", perPageStr)
		}
		return nil
	}
}

// ClientOption provides a variadic option for configuring the client
type ClientOption func(c *Client) error

var defaultUserAgent = sync.OnceValue(func() string {
	libraryVersion := "unknown"
	buildInfo, ok := debug.ReadBuildInfo()
	if ok {
		for _, dep := range buildInfo.Deps {
			if dep.Path == "github.com/planetscale/planetscale-go" {
				libraryVersion = dep.Version
				break
			}
		}
	}

	return "planetscale-go/" + libraryVersion
})

// WithUserAgent overrides the User-Agent header.
func WithUserAgent(userAgent string) ClientOption {
	return func(c *Client) error {
		c.UserAgent = fmt.Sprintf("%s %s", userAgent, c.UserAgent)
		return nil
	}
}

// WithRequestHeaders sets the request headers for every HTTP request.
func WithRequestHeaders(headers map[string]string) ClientOption {
	return func(c *Client) error {
		for k, v := range headers {
			c.headers[k] = v
		}

		return nil
	}
}

// WithBaseURL overrides the base URL for the API.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) error {
		parsedURL, err := url.Parse(baseURL)
		if err != nil {
			return err
		}

		c.baseURL = parsedURL
		return nil
	}
}

// WithAccessToken configures a client with the given PlanetScale access token.
func WithAccessToken(token string) ClientOption {
	return func(c *Client) error {
		if token == "" {
			return errors.New("missing access token")
		}

		tokenSource := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})

		// make sure we use our own HTTP client
		ctx := context.WithValue(context.Background(), oauth2.HTTPClient, c.client)
		oauthClient := oauth2.NewClient(ctx, tokenSource)

		c.client = oauthClient
		return nil
	}
}

// WithDPoPAccessToken configures a client with an access token bound to a DPoP key.
func WithDPoPAccessToken(token string, key *dpop.Key) ClientOption {
	return func(c *Client) error {
		if token == "" {
			return errors.New("missing access token")
		}
		c.client.Transport = NewDPoPTransport(c.client.Transport, token, key)
		return nil
	}
}

// WithServiceToken configures a client with the given PlanetScale Service Token
func WithServiceToken(name, token string) ClientOption {
	return func(c *Client) error {
		if token == "" || name == "" {
			return errors.New("missing token name and string")
		}

		transport := serviceTokenTransport{
			rt:        c.client.Transport,
			token:     token,
			tokenName: name,
		}

		c.client.Transport = &transport
		return nil
	}
}

// WithHTTPClient configures the PlanetScale client with the given HTTP client.
func WithHTTPClient(client *http.Client) ClientOption {
	return func(c *Client) error {
		if client == nil {
			client = cleanhttp.DefaultClient()
		}

		c.client = client
		return nil
	}
}

// NewClient instantiates an instance of the PlanetScale API client.
func NewClient(opts ...ClientOption) (*Client, error) {
	baseURL, err := url.Parse(DefaultBaseURL)
	if err != nil {
		return nil, err
	}

	c := &Client{
		client:    cleanhttp.DefaultClient(),
		baseURL:   baseURL,
		UserAgent: defaultUserAgent(),
		headers:   make(map[string]string, 0),
	}

	for _, opt := range opts {
		err := opt(c)
		if err != nil {
			return nil, err
		}
	}

	// Access and service tokens are attached by RoundTrippers on every hop.
	// net/http only strips Authorization from Request.Header on cross-host
	// redirects, so without this policy a 3xx Location to another host would
	// re-send credentials. Match the exact-host guard used by pscale api.
	c.client.CheckRedirect = SameHostCheckRedirect(c.baseURL.Hostname())

	c.AuditLogs = &auditlogsService{client: c}
	c.AuthAttempts = &authAttemptsService{client: c}
	c.ApprovalRequests = &approvalRequestsService{client: c}
	c.AuthAttemptExports = &authAttemptExportsService{client: c}
	c.BackupPolicies = &backupPoliciesService{client: c}
	c.Backups = &backupsService{client: c}
	c.BranchInfrastructure = &branchInfrastructureService{client: c}
	c.BranchMaintenance = &branchMaintenanceService{client: c}
	c.D1ImportNotifications = &d1ImportNotificationsService{client: c}
	c.DatabaseBranches = &databaseBranchesService{client: c}
	c.Databases = &databasesService{client: c}
	c.DeployRequests = &deployRequestsService{client: c}
	c.Events = &eventsService{client: c}
	c.InsightsAgent = &insightsAgentService{client: c}
	c.Invoices = &invoicesService{client: c}
	c.Keyspaces = &keyspacesService{client: c}
	c.Logs = &logsService{client: c}
	c.LookupVindex = &lookupVindexService{client: c}
	c.MaintenanceEvents = &maintenanceEventsService{client: c}
	c.MaintenanceSchedules = &maintenanceSchedulesService{client: c}
	c.Materialize = &materializeService{client: c}
	c.Metrics = &metricsService{client: c}
	c.MoveTables = &moveTablesService{client: c}
	c.NekiAdmins = &nekiAdminsService{client: c}
	c.NekiChanges = &nekiChangesService{client: c}
	c.NekiExternalShards = &nekiExternalShardsService{client: c}
	c.NekiRouters = &nekiRoutersService{client: c}
	c.NekiSidecars = &nekiSidecarsService{client: c}
	c.NekiShardConfigurationProfiles = &nekiShardConfigurationProfilesService{client: c}
	c.NekiShards = &nekiShardsService{client: c}
	c.Organizations = &organizationsService{client: c}
	c.OrganizationSSO = &organizationSSOService{client: c}
	c.Passwords = &passwordsService{client: c}
	c.PaymentMethods = &billingPaymentMethodsService{client: c}
	c.PaymentMethodSetups = &billingPaymentMethodSetupsService{client: c}
	c.PlannedReparentShard = &plannedReparentShardService{client: c}
	c.PostgresBranches = &postgresBranchesService{client: c}
	c.PostgresBouncers = &postgresBouncersService{client: c}
	c.PostgresCIDRs = &postgresCIDRsService{client: c}
	postgresDedicatedReadReplicas := &postgresDedicatedReadReplicasService{client: c}
	c.PostgresDedicatedReadReplicas = postgresDedicatedReadReplicas
	c.PostgresReadOnlyReplicas = postgresDedicatedReadReplicas
	c.PostgresRoles = &postgresRolesService{client: c}
	c.PostgresSwitchovers = &postgresSwitchoversService{client: c}
	c.PostgresVersions = &postgresVersionsService{client: c}
	c.Processlist = &processlistService{client: c}
	c.QueryInsights = &queryInsightsService{client: c}
	c.QueryPatterns = &queryPatternsService{client: c}
	c.ReadOnlyRegions = &readOnlyRegionsService{client: c}
	c.Regions = &regionsService{client: c}
	c.SchemaRecommendations = &schemaRecommendationService{client: c}
	c.ServiceTokens = &serviceTokenService{client: c}
	c.TrafficBudgets = &trafficBudgetsService{client: c}
	c.TrafficRules = &trafficRulesService{client: c}
	c.Users = &usersService{client: c}
	c.VDiff = &vdiffService{client: c}
	c.Vtctld = &vtctldService{client: c}
	c.OIDCTrusts = &oidcTrustsService{client: c}
	c.Webhooks = &webhooksService{client: c}
	c.Workflows = &workflowsService{client: c}

	return c, nil
}

// do makes an HTTP request and populates the given struct v from the response.
func (c *Client) do(ctx context.Context, req *http.Request, v interface{}) error {
	_, err := c.doWithHeaders(ctx, req, v)
	return err
}

func (c *Client) doWithHeaders(ctx context.Context, req *http.Request, v interface{}) (http.Header, error) {
	res, err := c.client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	return res.Header, c.handleResponse(ctx, res, v)
}

// handleResponse makes an HTTP request and populates the given struct v from
// the response.  This is meant for internal testing and shouldn't be used
// directly. Instead please use `Client.do`.
func (c *Client) handleResponse(ctx context.Context, res *http.Response, v interface{}) (retErr error) {
	defer func() {
		var apiErr *Error
		if res.StatusCode >= 400 && errors.As(retErr, &apiErr) {
			apiErr.HTTPStatus = res.StatusCode
		}
	}()

	out, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}

	if res.StatusCode >= 400 {
		// errorResponse represents an error response from the API
		type errorResponse struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}

		statusErrCode := errorCodeForHTTPStatus(res.StatusCode)
		errorRes := &errorResponse{}
		err = json.Unmarshal(out, errorRes)
		if err != nil {
			var jsonErr *json.SyntaxError
			if errors.As(err, &jsonErr) {
				if statusErrCode != "" {
					return &Error{
						msg:  http.StatusText(res.StatusCode),
						Code: statusErrCode,
						Meta: map[string]string{
							"body":        string(out),
							"err":         jsonErr.Error(),
							"http_status": http.StatusText(res.StatusCode),
						},
					}
				}

				return &Error{
					msg:  fmt.Sprintf("received HTTP %d with a malformed error response body: %s", res.StatusCode, bodySnippet(out)),
					Code: ErrResponseMalformed,
					Meta: map[string]string{
						"body":        string(out),
						"err":         jsonErr.Error(),
						"http_status": http.StatusText(res.StatusCode),
					},
				}
			}
			return err
		}

		// json.Unmarshal doesn't return an error if the response
		// body has a different protocol then "ErrorResponse". We
		// check here to make sure that errorRes is populated. If
		// not, we return the full response back to the user, so
		// they can debug the issue.
		// TODO(fatih): fix the behavior on the API side
		if *errorRes == (errorResponse{}) {
			// Parameter validation failures (e.g. from the branch changes
			// endpoint) use a nested errors shape instead of {code, message}:
			// {"errors":[{"namespace":"pgconf","name":"max_connections","errors":["..."]}]}
			if err := parameterErrorsToError(out); err != nil {
				return err
			}

			if statusErrCode != "" {
				return &Error{
					msg:  http.StatusText(res.StatusCode),
					Code: statusErrCode,
					Meta: map[string]string{
						"body":        string(out),
						"http_status": http.StatusText(res.StatusCode),
					},
				}
			}

			// Show the actual response body: it is the only clue to what went
			// wrong, and burying it in Meta hides it from the user.
			return &Error{
				msg:  fmt.Sprintf("received HTTP %d with an unrecognized error response: %s", res.StatusCode, bodySnippet(out)),
				Code: ErrInternal,
				Meta: map[string]string{
					"body":        string(out),
					"http_status": http.StatusText(res.StatusCode),
				},
			}
		}

		var errCode ErrorCode
		switch errorRes.Code {
		case "not_found":
			errCode = ErrNotFound
		case "unauthorized":
			errCode = ErrPermission
		case "bad_request", "invalid_params":
			errCode = ErrInvalid
		case "unprocessable":
			errCode = ErrRetry
		}
		if errCode == "" {
			errCode = statusErrCode
		}

		return &Error{
			msg:     errorRes.Message,
			Code:    errCode,
			APICode: errorRes.Code,
		}
	}

	// this means we don't care about unmarshaling the response body into v
	if v == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}

	err = json.Unmarshal(out, &v)
	if err != nil {
		var jsonErr *json.SyntaxError
		if errors.As(err, &jsonErr) {
			return &Error{
				msg:  "malformed response body received",
				Code: ErrResponseMalformed,
				Meta: map[string]string{
					"body":        string(out),
					"http_status": http.StatusText(res.StatusCode),
				},
			}
		}
		return err
	}

	return nil
}

// RequestOption allows for customizing HTTP requests
type RequestOption func(*requestOptions)

type requestOptions struct {
	queryParams url.Values
}

// WithQueryParams sets query parameters for the request
func WithQueryParams(params url.Values) RequestOption {
	return func(opts *requestOptions) {
		opts.queryParams = params
	}
}

func (c *Client) newRequest(method string, path string, body interface{}, opts ...RequestOption) (*http.Request, error) {
	if err := validatePath(path); err != nil {
		return nil, err
	}

	u, err := c.baseURL.Parse(path)
	if err != nil {
		return nil, err
	}

	// Apply options
	reqOpts := &requestOptions{}
	for _, opt := range opts {
		opt(reqOpts)
	}

	// Set query parameters if provided
	if reqOpts.queryParams != nil {
		u.RawQuery = reqOpts.queryParams.Encode()
	}

	var req *http.Request
	switch method {
	case http.MethodGet:
		req, err = http.NewRequest(method, u.String(), nil)
		if err != nil {
			return nil, err
		}
	default:
		buf := new(bytes.Buffer)
		if body != nil {
			err = json.NewEncoder(buf).Encode(body)
			if err != nil {
				return nil, err
			}
		}

		req, err = http.NewRequest(method, u.String(), buf)
		if err != nil {
			return nil, err
		}

		req.Header.Set("Content-Type", jsonMediaType)
	}

	req.Header.Set("Accept", jsonMediaType)
	req.Header.Set("User-Agent", c.UserAgent)

	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	return req, nil
}

type serviceTokenTransport struct {
	rt        http.RoundTripper
	token     string
	tokenName string
}

// bodySnippet collapses an HTTP response body to a short single line so it
// can be included in an error message without flooding the terminal.
func bodySnippet(body []byte) string {
	s := strings.Join(strings.Fields(string(body)), " ")
	if s == "" {
		return "(empty body)"
	}
	const max = 300
	if len(s) > max {
		s = s[:max] + "..."
	}
	return s
}

// parameterErrorsToError converts the parameter validation error shape
// returned by the branch changes endpoint into an Error. It returns nil when
// the body does not match that shape.
func parameterErrorsToError(body []byte) error {
	var res struct {
		Errors []struct {
			Namespace string   `json:"namespace"`
			Name      string   `json:"name"`
			Errors    []string `json:"errors"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res.Errors) == 0 {
		return nil
	}

	var msgs []string
	for _, e := range res.Errors {
		// Skip elements that don't match the parameter error shape rather
		// than discarding messages already collected from valid ones.
		if e.Name == "" || len(e.Errors) == 0 {
			continue
		}
		key := e.Name
		if e.Namespace != "" {
			key = e.Namespace + "." + e.Name
		}
		for _, msg := range e.Errors {
			msgs = append(msgs, key+": "+msg)
		}
	}
	if len(msgs) == 0 {
		return nil
	}

	return &Error{
		msg:  strings.Join(msgs, "; "),
		Code: ErrInvalid,
	}
}

func errorCodeForHTTPStatus(statusCode int) ErrorCode {
	switch statusCode {
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return ""
	}
}

func (t *serviceTokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Add("Authorization", t.tokenName+":"+t.token)
	return t.rt.RoundTrip(req)
}

// NewDPoPTransport sends token with the DPoP scheme and a new proof on every request.
func NewDPoPTransport(rt http.RoundTripper, token string, key *dpop.Key) http.RoundTripper {
	if rt == nil {
		rt = http.DefaultTransport
	}
	return &dpopTransport{rt: rt, token: token, key: key}
}

type dpopTransport struct {
	rt    http.RoundTripper
	token string
	key   *dpop.Key
}

func (t *dpopTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	proof, err := t.key.Proof(req.Method, req.URL.String(), t.token)
	if err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "DPoP "+t.token)
	req.Header.Set("DPoP", proof)
	return t.rt.RoundTrip(req)
}

// SameHostCheckRedirect returns a CheckRedirect func that refuses redirects whose hostname differs from the
// configured API host. Returning http.ErrUseLastResponse stops the credential-
// bearing client before RoundTrip can attach Authorization to the new host.
// Sibling subdomains (evil.example.com vs api.example.com) are treated as
// different hosts.
func SameHostCheckRedirect(apiHost string) func(req *http.Request, via []*http.Request) error {
	apiHost = strings.ToLower(apiHost)
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}

		originalHost := apiHost
		if originalHost == "" && len(via) > 0 {
			originalHost = strings.ToLower(via[0].URL.Hostname())
		}
		if originalHost != strings.ToLower(req.URL.Hostname()) {
			return http.ErrUseLastResponse
		}
		return nil
	}
}

// Error represents common errors originating from the Client.
type Error struct {
	// msg contains the human readable string
	msg string

	// Code specifies the error code. i.e; NotFound, RateLimited, etc...
	Code ErrorCode

	// APICode is the raw code from the API error JSON body (e.g.
	// "schema_mutation_blocked"). Empty when the response had no code field.
	APICode string

	// HTTPStatus is the error response's status code, or 0 if there was no
	// HTTP error response.
	HTTPStatus int

	// Meta contains additional information depending on the error code. As an
	// example, if the Code is "ErrResponseMalformed", the map will be: ["body"]
	// = "body of the response"
	Meta map[string]string
}

// Error returns the string representation of the error.
func (e *Error) Error() string { return e.msg }

// CursorPaginatedResponse provides a generic means of wrapping a paginated
// response.
type CursorPaginatedResponse[T any] struct {
	Data    []T  `json:"data"`
	HasNext bool `json:"has_next"`
	HasPrev bool `json:"has_prev"`
	// CursorStart is the ending cursor of the previous page.
	CursorStart *string `json:"cursor_start"`

	// CursorEnd is the starting cursor of the next page.
	CursorEnd *string `json:"cursor_end"`
}

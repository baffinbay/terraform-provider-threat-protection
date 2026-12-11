package provider

import (
	"context"
	"fmt"
	"regexp"

	"github.com/baffinbay/terraform-provider-threat-protection/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	httpProxyTrafficConfigType    = "httpProxy"
	httpProxyTrafficConfigVersion = "0.1.0"
	httpProxyDefaultCRSVersion    = "4.*.*"
	httpProxyDefaultHSTSMaxAge    = int64(14_515_200)

	httpProxyCacheStrategyDisabled               = "DISABLED"
	httpProxyCacheStrategyBackendResponseHeaders = "BACKEND_RESPONSE_HEADERS"
)

var httpProxyCRSVersionPattern = regexp.MustCompile(`^[0-9]+\.(?:[0-9]+\.(?:[0-9]+|\*)|\*\.\*)$`)

var _ resource.Resource = &HTTPProxyResource{}
var _ resource.ResourceWithImportState = &HTTPProxyResource{}
var _ resource.ResourceWithModifyPlan = &HTTPProxyResource{}
var _ resource.ResourceWithValidateConfig = &HTTPProxyResource{}

func NewHTTPProxyResource() resource.Resource {
	return &HTTPProxyResource{}
}

type HTTPProxyResource struct {
	configuredResource
}

type HTTPProxyResourceModel struct {
	ID                   types.String                    `tfsdk:"id"`
	Name                 types.String                    `tfsdk:"name"`
	DeploymentState      types.String                    `tfsdk:"deployment_state"`
	ConnectionReuse      types.Bool                      `tfsdk:"connection_reuse_enabled"`
	Frontend             *HTTPProxyFrontendModel         `tfsdk:"frontend"`
	Backend              *HTTPProxyBackendModel          `tfsdk:"backend"`
	ProtocolSettings     *HTTPProxyProtocolSettingsModel `tfsdk:"protocol_settings"`
	BotProtection        *HTTPProxyBotProtectionModel    `tfsdk:"bot_protection"`
	DataProtection       *HTTPProxyDataProtectionModel   `tfsdk:"data_protection"`
	CustomPages          []HTTPProxyCustomPageModel      `tfsdk:"custom_pages"`
	WAF                  *HTTPProxyWAFModel              `tfsdk:"waf"`
	RateLimiting         *HTTPProxyRateLimitingModel     `tfsdk:"rate_limiting"`
	IPBasedAccessControl *HTTPProxyIPAccessControlModel  `tfsdk:"ip_based_access_control"`
	TrafficRules         []HTTPProxyTrafficRuleModel     `tfsdk:"traffic_rules"`
	CachePolicy          *HTTPProxyCachePolicyModel      `tfsdk:"cache_policy"`
}

type HTTPProxyFrontendModel struct {
	ConnectionType                types.String                                 `tfsdk:"connection_type"`
	IPv4                          types.String                                 `tfsdk:"ipv4"`
	IPv6                          types.String                                 `tfsdk:"ipv6"`
	Port                          types.Int64                                  `tfsdk:"port"`
	RedirectHTTP                  types.Bool                                   `tfsdk:"redirect_http"`
	Hosts                         []HTTPProxyFrontendHostModel                 `tfsdk:"hosts"`
	HSTS                          *HTTPProxyHSTSModel                          `tfsdk:"hsts"`
	ClientCertificateVerification *HTTPProxyClientCertificateVerificationModel `tfsdk:"client_certificate_verification"`
}

type HTTPProxyFrontendHostModel struct {
	Host          types.String `tfsdk:"host"`
	CertificateID types.String `tfsdk:"certificate_id"`
	TLSConfig     types.String `tfsdk:"tls_config"`
}

type HTTPProxyHSTSModel struct {
	Enabled           types.Bool  `tfsdk:"enabled"`
	MaxAge            types.Int64 `tfsdk:"max_age"`
	IncludeSubdomains types.Bool  `tfsdk:"include_subdomains"`
	Preload           types.Bool  `tfsdk:"preload"`
}

type HTTPProxyClientCertificateVerificationModel struct {
	Mode             types.String   `tfsdk:"mode"`
	CACertificateIDs []types.String `tfsdk:"ca_certificate_ids"`
}

type HTTPProxyBackendModel struct {
	Hosts          []HTTPProxyBackendHostModel `tfsdk:"hosts"`
	DeliveryMethod types.String                `tfsdk:"delivery_method"`
	ServerName     types.String                `tfsdk:"server_name"`
	TLSSettings    *HTTPProxyTLSSettingsModel  `tfsdk:"tls_settings"`
}

type HTTPProxyBackendHostModel struct {
	Address types.String `tfsdk:"address"`
	Port    types.Int64  `tfsdk:"port"`
}

type HTTPProxyTLSSettingsModel struct {
	ClientCertificateID types.String                     `tfsdk:"client_certificate_id"`
	VerifyCertificate   *HTTPProxyVerifyCertificateModel `tfsdk:"verify_certificate"`
}

type HTTPProxyVerifyCertificateModel struct {
	Mode             types.String   `tfsdk:"mode"`
	CACertificateIDs []types.String `tfsdk:"ca_certificate_ids"`
}

type HTTPProxyProtocolSettingsModel struct {
	Version          types.String `tfsdk:"version"`
	EnableWebsockets types.Bool   `tfsdk:"enable_websockets"`
}

type HTTPProxyBotProtectionModel struct {
	Strategy           types.String `tfsdk:"strategy"`
	ChallengeType      types.String `tfsdk:"challenge_type"`
	LinkPreviewEnabled types.Bool   `tfsdk:"link_preview_enabled"`
}

type HTTPProxyCachePolicyModel struct {
	Strategy types.String `tfsdk:"strategy"`
}

type HTTPProxyDataProtectionModel struct {
	LogRedaction *HTTPProxyLogRedactionModel `tfsdk:"log_redaction"`
}

type HTTPProxyLogRedactionModel struct {
	Headers []types.String `tfsdk:"headers"`
	Cookies []types.String `tfsdk:"cookies"`
}

type HTTPProxyCustomPageModel struct {
	ID   types.String `tfsdk:"id"`
	Type types.String `tfsdk:"type"`
}

type HTTPProxyRateLimitingModel struct {
	Strategy              types.String                 `tfsdk:"strategy"`
	Overall               *HTTPProxyRateLimitRuleModel `tfsdk:"overall"`
	PerPath               *HTTPProxyRateLimitRuleModel `tfsdk:"per_path"`
	IPRateLimitMultiplier types.Int64                  `tfsdk:"ip_rate_limit_multiplier"`
	BySourceIP            *HTTPProxyRateLimitRuleModel `tfsdk:"by_source_ip"`
	BySourceIPAndURL      *HTTPProxyRateLimitRuleModel `tfsdk:"by_source_ip_and_url"`
	Exclusions            []types.String               `tfsdk:"exclusions"`
}

type HTTPProxyRateLimitRuleModel struct {
	Enforcement types.String                 `tfsdk:"enforcement"`
	Rate        *HTTPProxyRateLimitRateModel `tfsdk:"rate"`
	Burst       types.Int64                  `tfsdk:"burst"`
}

type HTTPProxyRateLimitRateModel struct {
	Value types.Int64  `tfsdk:"value"`
	Unit  types.String `tfsdk:"unit"`
}

type HTTPProxyIPAccessControlModel struct {
	DefaultPolicy types.String                        `tfsdk:"default_policy"`
	Rules         *HTTPProxyIPAccessControlRulesModel `tfsdk:"rules"`
}

type HTTPProxyIPAccessControlRulesModel struct {
	IPRanges      []HTTPProxyIPRangeRuleModel      `tfsdk:"ip_ranges"`
	IPLists       []HTTPProxyIPListRuleModel       `tfsdk:"ip_lists"`
	KnownServices []HTTPProxyKnownServiceRuleModel `tfsdk:"known_services"`
	GeoLocations  []HTTPProxyGeoLocationRuleModel  `tfsdk:"geo_locations"`
	ASNs          []HTTPProxyASNRuleModel          `tfsdk:"asns"`
}

type HTTPProxyIPRangeRuleModel struct {
	Policy              types.String `tfsdk:"policy"`
	Address             types.String `tfsdk:"address"`
	Note                types.String `tfsdk:"note"`
	BypassBotProtection types.Bool   `tfsdk:"bypass_bot_protection"`
}

type HTTPProxyIPListRuleModel struct {
	Policy              types.String `tfsdk:"policy"`
	ID                  types.String `tfsdk:"id"`
	BypassBotProtection types.Bool   `tfsdk:"bypass_bot_protection"`
}

type HTTPProxyKnownServiceRuleModel struct {
	Policy              types.String `tfsdk:"policy"`
	ID                  types.String `tfsdk:"id"`
	Note                types.String `tfsdk:"note"`
	BypassBotProtection types.Bool   `tfsdk:"bypass_bot_protection"`
}

type HTTPProxyGeoLocationRuleModel struct {
	Policy types.String `tfsdk:"policy"`
	Region types.String `tfsdk:"region"`
	Note   types.String `tfsdk:"note"`
}

type HTTPProxyASNRuleModel struct {
	Policy types.String `tfsdk:"policy"`
	ASN    types.Int64  `tfsdk:"asn"`
	Note   types.String `tfsdk:"note"`
}

type HTTPProxyWAFModel struct {
	Enforcement        types.String                       `tfsdk:"enforcement"`
	ParanoiaLevel      types.Int64                        `tfsdk:"paranoia_level"`
	CoreRuleSetVersion types.String                       `tfsdk:"core_rule_set_version"`
	MatchedDataEnabled types.Bool                         `tfsdk:"matched_data_enabled"`
	SourceExclusions   *HTTPProxySourceExclusionsModel    `tfsdk:"source_exclusions"`
	HTTPCompliance     *HTTPProxyHTTPComplianceModel      `tfsdk:"http_compliance"`
	PathExclusions     []HTTPProxyWAFPathExclusionModel   `tfsdk:"path_exclusions"`
	CookieExclusions   []HTTPProxyWAFCookieExclusionModel `tfsdk:"cookie_exclusions"`
	StagedWAF          *HTTPProxyStagedWAFModel           `tfsdk:"staged_waf"`
}

type HTTPProxySourceExclusionsModel struct {
	Enabled types.Bool     `tfsdk:"enabled"`
	Sources []types.String `tfsdk:"sources"`
}

type HTTPProxyHTTPComplianceModel struct {
	ParameterLimit  *HTTPProxyParameterLimitModel                `tfsdk:"parameter_limit"`
	AllowedMethods  []types.String                               `tfsdk:"allowed_methods"`
	AllowedVersions []types.String                               `tfsdk:"allowed_versions"`
	ResourceConfigs []HTTPProxyHTTPComplianceResourceConfigModel `tfsdk:"resource_configs"`
}

type HTTPProxyParameterLimitModel struct {
	Enabled types.Bool  `tfsdk:"enabled"`
	Limit   types.Int64 `tfsdk:"limit"`
}

type HTTPProxyHTTPComplianceResourceConfigModel struct {
	Matches                      []types.String `tfsdk:"matches"`
	ParseJSONEnabled             types.Bool     `tfsdk:"parse_json_enabled"`
	ParseXMLEnabled              types.Bool     `tfsdk:"parse_xml_enabled"`
	ParseMultipartRequestEnabled types.Bool     `tfsdk:"parse_multipart_request_enabled"`
}

type HTTPProxyWAFPathExclusionModel struct {
	Match      types.String   `tfsdk:"match"`
	DisableAll types.Bool     `tfsdk:"disable_all"`
	RuleIDs    []types.String `tfsdk:"rule_ids"`
}

type HTTPProxyWAFCookieExclusionModel struct {
	CookieName      types.String   `tfsdk:"cookie_name"`
	ExcludeAllRules types.Bool     `tfsdk:"exclude_all_rules"`
	RuleIDs         []types.String `tfsdk:"rule_ids"`
}

type HTTPProxyStagedWAFModel struct {
	State              types.String                       `tfsdk:"state"`
	Mode               types.String                       `tfsdk:"mode"`
	ParanoiaLevel      types.Int64                        `tfsdk:"paranoia_level"`
	CoreRuleSetVersion types.String                       `tfsdk:"core_rule_set_version"`
	PathExclusions     []HTTPProxyWAFPathExclusionModel   `tfsdk:"path_exclusions"`
	CookieExclusions   []HTTPProxyWAFCookieExclusionModel `tfsdk:"cookie_exclusions"`
}

type HTTPProxyTrafficRuleModel struct {
	Name               types.String                             `tfsdk:"name"`
	MatchingConditions []HTTPProxyTrafficMatchingConditionModel `tfsdk:"matching_conditions"`
	Actions            *HTTPProxyTrafficRuleActionsModel        `tfsdk:"actions"`
}

type HTTPProxyTrafficMatchingConditionModel struct {
	Paths []types.String                      `tfsdk:"paths"`
	Hosts *HTTPProxyTrafficRuleHostMatchModel `tfsdk:"hosts"`
}

type HTTPProxyTrafficRuleHostMatchModel struct {
	Type   types.String   `tfsdk:"type"`
	Values []types.String `tfsdk:"values"`
}

type HTTPProxyTrafficRuleActionsModel struct {
	Backends      []HTTPProxyBackendHostModel             `tfsdk:"backends"`
	Headers       []HTTPProxyHeaderModel                  `tfsdk:"headers"`
	HostHeader    types.String                            `tfsdk:"host_header"`
	Redirect      *HTTPProxyRedirectModel                 `tfsdk:"redirect"`
	RateLimit     *HTTPProxyTrafficRateLimitModel         `tfsdk:"rate_limit"`
	MaxBodySize   *HTTPProxyMaximumBodySizeModel          `tfsdk:"max_body_size"`
	BotProtection *HTTPProxyTrafficRuleBotProtectionModel `tfsdk:"bot_protection"`
}

type HTTPProxyHeaderModel struct {
	Key   types.String `tfsdk:"key"`
	Value types.String `tfsdk:"value"`
}

type HTTPProxyTrafficRuleBotProtectionModel struct {
	Strategy types.String `tfsdk:"strategy"`
}

type HTTPProxyRedirectModel struct {
	URL                types.String `tfsdk:"url"`
	StatusCode         types.Int64  `tfsdk:"status_code"`
	AppendOriginalPath types.Bool   `tfsdk:"append_original_path"`
}

type HTTPProxyTrafficRateLimitModel struct {
	BySourceIP       *HTTPProxyRateLimitRuleModel `tfsdk:"by_source_ip"`
	BySourceIPAndURL *HTTPProxyRateLimitRuleModel `tfsdk:"by_source_ip_and_url"`
}

type HTTPProxyMaximumBodySizeModel struct {
	Enforcement types.String `tfsdk:"enforcement"`
	ValueBytes  types.Int64  `tfsdk:"value_bytes"`
}

func (r *HTTPProxyResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_http_proxy"
}

func (r *HTTPProxyResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Baffin Bay HTTP Proxy traffic configuration.",
		Attributes: map[string]schema.Attribute{
			"id":                       schema.StringAttribute{Computed: true, MarkdownDescription: "The HTTP Proxy traffic configuration ID.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name":                     schema.StringAttribute{Required: true, MarkdownDescription: "The HTTP Proxy traffic configuration name."},
			"deployment_state":         schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("UNDEPLOYED"), Validators: []validator.String{stringvalidator.OneOf("DEPLOYED", "UNDEPLOYED")}},
			"connection_reuse_enabled": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
			"frontend":                 httpProxyFrontendAttribute(),
			"backend":                  httpProxyBackendAttribute(),
			"protocol_settings":        httpProxyProtocolSettingsAttribute(),
			"bot_protection":           httpProxyBotProtectionAttribute(),
			"data_protection":          httpProxyDataProtectionAttribute(),
			"custom_pages":             httpProxyCustomPagesAttribute(),
			"waf":                      httpProxyWAFAttribute(),
			"rate_limiting":            httpProxyRateLimitingAttribute(),
			"ip_based_access_control":  httpProxyIPAccessControlAttribute(),
			"traffic_rules":            httpProxyTrafficRulesAttribute(),
			"cache_policy":             httpProxyCachePolicyAttribute(),
		},
	}
}

func httpProxyFrontendAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Required: true,
		Attributes: map[string]schema.Attribute{
			"connection_type": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("SECURE", "PLAINTEXT")}},
			"ipv4":            schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.AtLeastOneOf(path.Expressions{path.MatchRelative().AtParent().AtName("ipv6")}...)}},
			"ipv6":            schema.StringAttribute{Optional: true},
			"port":            schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.Between(1, 65535)}},
			"redirect_http":   schema.BoolAttribute{Optional: true, Computed: true},
			"hosts": schema.ListNestedAttribute{Required: true, Validators: []validator.List{listvalidator.SizeAtLeast(1)}, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"host":           schema.StringAttribute{Required: true},
				"certificate_id": schema.StringAttribute{Optional: true},
				"tls_config":     schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.OneOf("ADVANCED", "INTERMEDIATE")}},
			}}},
			"hsts": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
				"enabled":            schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
				"max_age":            schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(httpProxyDefaultHSTSMaxAge), Validators: []validator.Int64{int64validator.Between(1, 2_147_483_647)}},
				"include_subdomains": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
				"preload":            schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
			}},
			"client_certificate_verification": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
				"mode":               schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("DISABLED"), Validators: []validator.String{stringvalidator.OneOf("DISABLED", "VERIFY_AND_REJECT")}},
				"ca_certificate_ids": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
			}},
		},
	}
}

func httpProxyBackendAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Required: true,
		Attributes: map[string]schema.Attribute{
			"hosts": schema.ListNestedAttribute{Required: true, Validators: []validator.List{listvalidator.SizeAtLeast(1)}, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"address": schema.StringAttribute{Required: true},
				"port":    schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.Between(1, 65535)}},
			}}},
			"delivery_method": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("LEAST_CONNECTIONS"), Validators: []validator.String{stringvalidator.OneOf("ROUND_ROBIN", "LEAST_CONNECTIONS", "IP_HASH")}},
			"server_name":     schema.StringAttribute{Optional: true},
			"tls_settings": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
				"client_certificate_id": schema.StringAttribute{Optional: true},
				"verify_certificate": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
					"mode":               schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("SYSTEM_TRUSTSTORE"), Validators: []validator.String{stringvalidator.OneOf("DISABLED", "SYSTEM_TRUSTSTORE", "CUSTOM_TRUSTSTORE")}},
					"ca_certificate_ids": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
				}},
			}},
		},
	}
}

func httpProxyProtocolSettingsAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{Required: true, Attributes: map[string]schema.Attribute{
		"version":           schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("HTTP1.1", "HTTP2.0")}},
		"enable_websockets": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
	}}
}

func httpProxyCachePolicyAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional: true,
		Computed: true,
		MarkdownDescription: "Content caching for the HTTP Proxy. Defaults to `DISABLED` on create. " +
			"When omitted on update, the current policy is kept, including one set outside Terraform.",
		Attributes: map[string]schema.Attribute{
			"strategy": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(httpProxyCacheStrategyDisabled),
				MarkdownDescription: "`DISABLED` turns response caching off. `BACKEND_RESPONSE_HEADERS` turns response caching on " +
					"and uses the backend's response headers to decide what is cacheable.",
				Validators: []validator.String{stringvalidator.OneOf(httpProxyCacheStrategyDisabled, httpProxyCacheStrategyBackendResponseHeaders)},
			},
		},
	}
}

func httpProxyBotProtectionAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
		"strategy":             schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("AUTO"), Validators: []validator.String{stringvalidator.OneOf("ALWAYS_ON", "AUTO", "DISABLED")}},
		"challenge_type":       schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("JS"), Validators: []validator.String{stringvalidator.OneOf("HTTP", "JS")}},
		"link_preview_enabled": schema.BoolAttribute{Optional: true, Computed: true},
	}}
}

func httpProxyDataProtectionAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
		"log_redaction": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
			"headers": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
			"cookies": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
		}},
	}}
}

func httpProxyCustomPagesAttribute() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
		"id":   schema.StringAttribute{Required: true},
		"type": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("WAF_BLOCK", "429_RATE_LIMIT_BLOCK", "500_INTERNAL_ERROR", "502_NETWORK_ERROR", "503_UPSTREAM_SERVICE_UNAVAILABLE", "504_UPSTREAM_TIMEOUT")}},
	}}}
}

const (
	httpProxyRateLimitStrategyByIP            = "BY_IP"
	httpProxyRateLimitStrategyBySessionCookie = "BY_SESSION_COOKIE"
	httpProxyDefaultIPRateLimitMultiplier     = 100
)

func httpProxyRateLimitingAttribute() schema.SingleNestedAttribute {
	overall := httpProxyRateLimitRuleAttribute(true)
	overall.MarkdownDescription = "Rate limit enforced across the whole proxy, regardless of which path is requested. Counted per source IP with `BY_IP` and per session cookie with `BY_SESSION_COOKIE`."
	perPath := httpProxyRateLimitRuleAttribute(true)
	perPath.MarkdownDescription = "Rate limit enforced independently for each distinct path. Counted per source IP with `BY_IP` and per session cookie with `BY_SESSION_COOKIE`."
	bySourceIP := httpProxyRateLimitRuleAttribute(true)
	bySourceIP.DeprecationMessage = "Use strategy = \"BY_IP\" with overall instead. When strategy is BY_SESSION_COOKIE, this shows the disabled IP-based defaults."
	bySourceIP.MarkdownDescription = "Deprecated: use `strategy = \"BY_IP\"` with `overall` instead. Cannot be combined with `strategy`, `overall`, `per_path` or `ip_rate_limit_multiplier`. While `BY_SESSION_COOKIE` is active it shows the disabled IP-based defaults."
	bySourceIPAndURL := httpProxyRateLimitRuleAttribute(true)
	bySourceIPAndURL.DeprecationMessage = "Use strategy = \"BY_IP\" with per_path instead. When strategy is BY_SESSION_COOKIE, this shows the disabled IP-based defaults."
	bySourceIPAndURL.MarkdownDescription = "Deprecated: use `strategy = \"BY_IP\"` with `per_path` instead. Cannot be combined with `strategy`, `overall`, `per_path` or `ip_rate_limit_multiplier`. While `BY_SESSION_COOKIE` is active it shows the disabled IP-based defaults."
	return schema.SingleNestedAttribute{Optional: true, Computed: true, MarkdownDescription: "Global rate limiting. Omit the block to keep the current settings (`BY_IP` with the portal defaults on create).", Attributes: map[string]schema.Attribute{
		"strategy":                 schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "Rate limiting strategy: `BY_IP` limits requests per source IP address, `BY_SESSION_COOKIE` limits requests per session cookie. The two are mutually exclusive. Defaults to `BY_IP`.", Validators: []validator.String{stringvalidator.OneOf(httpProxyRateLimitStrategyByIP, httpProxyRateLimitStrategyBySessionCookie)}},
		"overall":                  overall,
		"per_path":                 perPath,
		"ip_rate_limit_multiplier": schema.Int64Attribute{Optional: true, Computed: true, MarkdownDescription: "Only valid with `BY_SESSION_COOKIE`. Multiplier applied to the rate limit for requests that cannot be attributed to a session cookie. Defaults to `100`.", Validators: []validator.Int64{int64validator.Between(1, 100000)}},
		"by_source_ip":             bySourceIP,
		"by_source_ip_and_url":     bySourceIPAndURL,
		"exclusions":               schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
	}}
}

func httpProxyRateLimitRuleAttribute(computed bool) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{Optional: true, Computed: computed, Attributes: map[string]schema.Attribute{
		"enforcement": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("BLOCK"), Validators: []validator.String{stringvalidator.OneOf("BLOCK", "DISABLED")}},
		"rate": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
			"value": schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(10), Validators: []validator.Int64{int64validator.Between(1, 10000)}},
			"unit":  schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("r/s"), Validators: []validator.String{stringvalidator.OneOf("r/s", "r/m")}},
		}},
		"burst": schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(100), Validators: []validator.Int64{int64validator.Between(1, 10000)}},
	}}
}

func httpProxyIPAccessControlAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
		"default_policy": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("ALLOW"), Validators: []validator.String{stringvalidator.OneOf("ALLOW", "BLOCK")}},
		"rules": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
			"ip_ranges": schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: httpProxyAccessRuleAttributes("address", true)}},
			"ip_lists": schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"policy":                schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("ALLOW", "BLOCK")}},
				"id":                    schema.StringAttribute{Required: true},
				"bypass_bot_protection": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
			}}},
			"known_services": schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: httpProxyAccessRuleAttributes("id", true)}},
			"geo_locations":  schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: httpProxyAccessRuleAttributes("region", false)}},
			"asns": schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"policy": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("ALLOW", "BLOCK")}},
				"asn":    schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.Between(0, 4_294_967_295)}},
				"note":   schema.StringAttribute{Optional: true},
			}}},
		}},
	}}
}

func httpProxyAccessRuleAttributes(valueName string, bypass bool) map[string]schema.Attribute {
	attrs := map[string]schema.Attribute{
		"policy":  schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("ALLOW", "BLOCK")}},
		valueName: schema.StringAttribute{Required: true},
		"note":    schema.StringAttribute{Optional: true},
	}
	if bypass {
		attrs["bypass_bot_protection"] = schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)}
	}
	return attrs
}

func httpProxyWAFAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
		"enforcement":           schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("LOG"), Validators: []validator.String{stringvalidator.OneOf("LOG", "BLOCK", "DISABLED")}},
		"paranoia_level":        schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(1), Validators: []validator.Int64{int64validator.Between(1, 4)}},
		"core_rule_set_version": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(httpProxyDefaultCRSVersion), Validators: []validator.String{stringvalidator.RegexMatches(httpProxyCRSVersionPattern, "must be a three-part CRS version selector such as 4.22.0, 4.22.*, or 4.*.*")}},
		"matched_data_enabled":  schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
		"source_exclusions": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
			"enabled": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
			"sources": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
		}},
		"http_compliance": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
			"parameter_limit": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
				"enabled": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
				"limit":   schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(500), Validators: []validator.Int64{int64validator.Between(1, 10000)}},
			}},
			"allowed_methods":  schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
			"allowed_versions": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.SizeAtLeast(1), listvalidator.UniqueValues(), listvalidator.ValueStringsAre(stringvalidator.OneOf("HTTP/1.0", "HTTP/1.1", "HTTP/2.0", "HTTP/2"))}},
			"resource_configs": schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"matches":                         schema.ListAttribute{Required: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.SizeAtLeast(1), listvalidator.UniqueValues()}},
				"parse_json_enabled":              schema.BoolAttribute{Required: true},
				"parse_xml_enabled":               schema.BoolAttribute{Required: true},
				"parse_multipart_request_enabled": schema.BoolAttribute{Required: true},
			}}},
		}},
		"path_exclusions":   httpProxyWAFPathExclusionsAttribute(true),
		"cookie_exclusions": httpProxyWAFCookieExclusionsAttribute(true),
		"staged_waf": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
			"state":                 schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("ENABLED", "DISABLED")}},
			"mode":                  schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("PARANOIA_LEVEL", "CRS_VERSION")}},
			"paranoia_level":        schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.Between(1, 4)}},
			"core_rule_set_version": schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.RegexMatches(httpProxyCRSVersionPattern, "must be a three-part CRS version selector such as 4.22.0, 4.22.*, or 4.*.*")}},
			"path_exclusions":       httpProxyWAFPathExclusionsAttribute(false),
			"cookie_exclusions":     httpProxyWAFCookieExclusionsAttribute(false),
		}},
	}}
}

func httpProxyWAFPathExclusionsAttribute(computed bool) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{Optional: true, Computed: computed, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
		"match":       schema.StringAttribute{Required: true},
		"disable_all": schema.BoolAttribute{Required: true},
		"rule_ids":    schema.ListAttribute{Required: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
	}}}
}

func httpProxyWAFCookieExclusionsAttribute(computed bool) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{Optional: true, Computed: computed, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
		"cookie_name":       schema.StringAttribute{Required: true},
		"exclude_all_rules": schema.BoolAttribute{Required: true},
		"rule_ids":          schema.ListAttribute{Required: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
	}}}
}

func httpProxyTrafficRulesAttribute() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{Optional: true, Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
		"name": schema.StringAttribute{Required: true},
		"matching_conditions": schema.ListNestedAttribute{Required: true, Validators: []validator.List{listvalidator.SizeAtLeast(1)}, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"paths": schema.ListAttribute{Required: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.SizeAtLeast(1), listvalidator.UniqueValues()}},
			"hosts": schema.SingleNestedAttribute{Required: true, Attributes: map[string]schema.Attribute{
				"type":   schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("ALL", "SELECT")}},
				"values": schema.ListAttribute{Optional: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.UniqueValues()}},
			}},
		}}},
		"actions": schema.SingleNestedAttribute{Required: true, Attributes: map[string]schema.Attribute{
			"backends": schema.ListNestedAttribute{Optional: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"address": schema.StringAttribute{Required: true},
				"port":    schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.Between(1, 65535)}},
			}}},
			"headers": schema.ListNestedAttribute{Optional: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"key":   schema.StringAttribute{Required: true},
				"value": schema.StringAttribute{Required: true},
			}}},
			"host_header": schema.StringAttribute{Optional: true},
			"redirect": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
				"url":                  schema.StringAttribute{Required: true},
				"status_code":          schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.OneOf(301, 302)}},
				"append_original_path": schema.BoolAttribute{Required: true},
			}},
			"rate_limit": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
				"by_source_ip":         httpProxyRateLimitRuleAttribute(false),
				"by_source_ip_and_url": httpProxyRateLimitRuleAttribute(false),
			}},
			"max_body_size": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
				"enforcement": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("ENABLED", "DISABLED")}},
				"value_bytes": schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.Between(1, 1_099_511_627_776)}},
			}},
			"bot_protection": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
				"strategy": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("DISABLED")}},
			}},
		}},
	}}}
}

func (r *HTTPProxyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	// The model can't hold an unknown list or block. Keep the framework's plan,
	// where unset computed values are unknown; Terraform plans again at apply
	// time with known values, and then the defaults below are applied.
	if hasUnknownNestedValue(req.Config.Raw) {
		return
	}

	var config HTTPProxyResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var prior HTTPProxyResourceModel
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	planned := mergeHTTPProxyPlan(config, prior, req.State.Raw.IsNull())
	if !req.State.Raw.IsNull() && r.client != nil {
		if err := r.resolveHTTPProxyCachePolicy(ctx, &planned); err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read the current cache policy of HTTP Proxy traffic config %q, got error: %s", planned.ID.ValueString(), err))
			return
		}
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &planned)...)
}

// resolveHTTPProxyCachePolicy fills in the cache policy from the API when neither
// the configuration nor the prior state has one. This only happens for state
// written before cache_policy existed when refresh is skipped. PUT treats a
// missing cachePolicy as DISABLED, so sending nothing would silently turn off
// caching that was enabled outside Terraform.
func (r *HTTPProxyResource) resolveHTTPProxyCachePolicy(ctx context.Context, planned *HTTPProxyResourceModel) error {
	if planned.CachePolicy != nil {
		return nil
	}
	tc, err := r.client.GetHTTPProxy(ctx, planned.ID.ValueString())
	if err != nil {
		return err
	}
	planned.CachePolicy = defaultHTTPProxyCachePolicy()
	if remote := tc.Data.Attributes.CachePolicy; remote != nil {
		planned.CachePolicy.Strategy = types.StringValue(remote.Strategy)
	}
	return nil
}

func mergeHTTPProxyPlan(config, prior HTTPProxyResourceModel, creating bool) HTTPProxyResourceModel {
	planned := config
	if creating {
		planned.ID = types.StringUnknown()
	} else {
		planned.ID = prior.ID
	}

	if planned.DeploymentState.IsNull() || planned.DeploymentState.IsUnknown() {
		planned.DeploymentState = prior.DeploymentState
		if creating || planned.DeploymentState.IsNull() || planned.DeploymentState.IsUnknown() {
			planned.DeploymentState = types.StringValue("UNDEPLOYED")
		}
	}
	if planned.ConnectionReuse.IsNull() || planned.ConnectionReuse.IsUnknown() {
		planned.ConnectionReuse = prior.ConnectionReuse
		if creating || planned.ConnectionReuse.IsNull() || planned.ConnectionReuse.IsUnknown() {
			planned.ConnectionReuse = types.BoolValue(true)
		}
	}

	defaultHTTPProxyCore(&planned)
	mergeHTTPProxyOptionalState(&planned, prior, creating)
	return planned
}

func defaultHTTPProxyCore(data *HTTPProxyResourceModel) {
	if data.Frontend != nil && data.Frontend.ConnectionType.ValueString() == "SECURE" {
		if data.Frontend.RedirectHTTP.IsNull() || data.Frontend.RedirectHTTP.IsUnknown() {
			data.Frontend.RedirectHTTP = types.BoolValue(true)
		}
		if data.Frontend.HSTS == nil {
			data.Frontend.HSTS = defaultHTTPProxyHSTS()
		} else {
			defaultHTTPProxyHSTSFields(data.Frontend.HSTS)
		}
		if data.Frontend.ClientCertificateVerification == nil {
			data.Frontend.ClientCertificateVerification = &HTTPProxyClientCertificateVerificationModel{Mode: types.StringValue("DISABLED"), CACertificateIDs: []types.String{}}
		} else {
			if data.Frontend.ClientCertificateVerification.Mode.IsNull() || data.Frontend.ClientCertificateVerification.Mode.IsUnknown() {
				data.Frontend.ClientCertificateVerification.Mode = types.StringValue("DISABLED")
			}
			if data.Frontend.ClientCertificateVerification.CACertificateIDs == nil {
				data.Frontend.ClientCertificateVerification.CACertificateIDs = []types.String{}
			}
		}
	}
	if data.Backend != nil {
		if data.Backend.DeliveryMethod.IsNull() || data.Backend.DeliveryMethod.IsUnknown() {
			data.Backend.DeliveryMethod = types.StringValue("LEAST_CONNECTIONS")
		}
		if data.Frontend != nil && data.Frontend.ConnectionType.ValueString() == "SECURE" && data.Backend.TLSSettings == nil {
			data.Backend.TLSSettings = defaultHTTPProxyTLSSettings()
		} else if data.Backend.TLSSettings != nil {
			if data.Backend.TLSSettings.VerifyCertificate == nil {
				data.Backend.TLSSettings.VerifyCertificate = &HTTPProxyVerifyCertificateModel{Mode: types.StringValue("SYSTEM_TRUSTSTORE"), CACertificateIDs: []types.String{}}
			} else {
				if data.Backend.TLSSettings.VerifyCertificate.Mode.IsNull() || data.Backend.TLSSettings.VerifyCertificate.Mode.IsUnknown() {
					data.Backend.TLSSettings.VerifyCertificate.Mode = types.StringValue("SYSTEM_TRUSTSTORE")
				}
				if data.Backend.TLSSettings.VerifyCertificate.CACertificateIDs == nil {
					data.Backend.TLSSettings.VerifyCertificate.CACertificateIDs = []types.String{}
				}
			}
		}
	}
	if data.ProtocolSettings != nil && (data.ProtocolSettings.EnableWebsockets.IsNull() || data.ProtocolSettings.EnableWebsockets.IsUnknown()) {
		data.ProtocolSettings.EnableWebsockets = types.BoolValue(false)
	}
}

func mergeHTTPProxyOptionalState(data *HTTPProxyResourceModel, prior HTTPProxyResourceModel, creating bool) {
	// Unlike the other optional blocks, an update without a configured or prior
	// cache policy stays unresolved here; ModifyPlan reads it from the API.
	if data.CachePolicy == nil {
		data.CachePolicy = prior.CachePolicy
		if creating {
			data.CachePolicy = defaultHTTPProxyCachePolicy()
		}
	} else if data.CachePolicy.Strategy.IsNull() {
		// Default only a missing strategy. An unknown one (computed from another
		// resource) must stay unknown, or Terraform rejects the plan.
		data.CachePolicy.Strategy = types.StringValue(httpProxyCacheStrategyDisabled)
	}
	if data.BotProtection == nil {
		data.BotProtection = prior.BotProtection
		if creating || data.BotProtection == nil {
			data.BotProtection = defaultHTTPProxyBotProtection()
		} else {
			defaultHTTPProxyBotProtectionFields(data.BotProtection, nil)
		}
	} else {
		defaultHTTPProxyBotProtectionFields(data.BotProtection, prior.BotProtection)
	}
	if data.DataProtection == nil {
		data.DataProtection = prior.DataProtection
		if creating || data.DataProtection == nil {
			data.DataProtection = defaultHTTPProxyDataProtection()
		}
	} else {
		defaultHTTPProxyDataProtectionFields(data.DataProtection)
	}
	if data.CustomPages == nil {
		data.CustomPages = prior.CustomPages
		if creating || data.CustomPages == nil {
			data.CustomPages = []HTTPProxyCustomPageModel{}
		}
	}
	if data.WAF == nil {
		data.WAF = prior.WAF
		if creating || data.WAF == nil {
			data.WAF = defaultHTTPProxyWAF()
		}
	} else {
		defaultHTTPProxyWAFFields(data.WAF)
	}
	if data.RateLimiting == nil {
		data.RateLimiting = prior.RateLimiting
		if creating || data.RateLimiting == nil {
			data.RateLimiting = defaultHTTPProxyRateLimiting()
		}
	}
	defaultHTTPProxyRateLimitingFields(data.RateLimiting)
	if data.IPBasedAccessControl == nil {
		data.IPBasedAccessControl = prior.IPBasedAccessControl
		if creating || data.IPBasedAccessControl == nil {
			data.IPBasedAccessControl = defaultHTTPProxyIPAccessControl()
		}
	} else {
		defaultHTTPProxyIPAccessControlFields(data.IPBasedAccessControl)
	}
	if data.TrafficRules == nil {
		data.TrafficRules = prior.TrafficRules
		if creating || data.TrafficRules == nil {
			data.TrafficRules = []HTTPProxyTrafficRuleModel{}
		}
	}
	for i := range data.TrafficRules {
		actions := data.TrafficRules[i].Actions
		if actions == nil || actions.RateLimit == nil {
			continue
		}
		if actions.RateLimit.BySourceIP == nil {
			actions.RateLimit.BySourceIP = defaultHTTPProxyRateLimitRule()
		} else {
			defaultHTTPProxyRateLimitRuleFields(actions.RateLimit.BySourceIP)
		}
		if actions.RateLimit.BySourceIPAndURL == nil {
			actions.RateLimit.BySourceIPAndURL = defaultHTTPProxyRateLimitRule()
		} else {
			defaultHTTPProxyRateLimitRuleFields(actions.RateLimit.BySourceIPAndURL)
		}
	}
}

func defaultHTTPProxyHSTS() *HTTPProxyHSTSModel {
	return &HTTPProxyHSTSModel{Enabled: types.BoolValue(false), MaxAge: types.Int64Value(httpProxyDefaultHSTSMaxAge), IncludeSubdomains: types.BoolValue(false), Preload: types.BoolValue(false)}
}

func defaultHTTPProxyHSTSFields(v *HTTPProxyHSTSModel) {
	if v.Enabled.IsNull() || v.Enabled.IsUnknown() {
		v.Enabled = types.BoolValue(false)
	}
	if v.MaxAge.IsNull() || v.MaxAge.IsUnknown() {
		v.MaxAge = types.Int64Value(httpProxyDefaultHSTSMaxAge)
	}
	if v.IncludeSubdomains.IsNull() || v.IncludeSubdomains.IsUnknown() {
		v.IncludeSubdomains = types.BoolValue(false)
	}
	if v.Preload.IsNull() || v.Preload.IsUnknown() {
		v.Preload = types.BoolValue(false)
	}
}

func defaultHTTPProxyTLSSettings() *HTTPProxyTLSSettingsModel {
	return &HTTPProxyTLSSettingsModel{VerifyCertificate: &HTTPProxyVerifyCertificateModel{Mode: types.StringValue("SYSTEM_TRUSTSTORE"), CACertificateIDs: []types.String{}}}
}

func defaultHTTPProxyCachePolicy() *HTTPProxyCachePolicyModel {
	return &HTTPProxyCachePolicyModel{Strategy: types.StringValue(httpProxyCacheStrategyDisabled)}
}

func defaultHTTPProxyBotProtection() *HTTPProxyBotProtectionModel {
	v := &HTTPProxyBotProtectionModel{Strategy: types.StringValue("AUTO"), ChallengeType: types.StringValue("JS"), LinkPreviewEnabled: types.BoolNull()}
	defaultHTTPProxyBotProtectionFields(v, nil)
	return v
}

func defaultHTTPProxyBotProtectionFields(v, prior *HTTPProxyBotProtectionModel) {
	if v.Strategy.IsNull() || v.Strategy.IsUnknown() {
		v.Strategy = types.StringValue("AUTO")
	}
	if v.ChallengeType.IsNull() || v.ChallengeType.IsUnknown() {
		v.ChallengeType = types.StringValue("JS")
	}
	if v.LinkPreviewEnabled.IsNull() || v.LinkPreviewEnabled.IsUnknown() {
		v.LinkPreviewEnabled = types.BoolValue(true)
		if prior != nil && !prior.LinkPreviewEnabled.IsNull() && !prior.LinkPreviewEnabled.IsUnknown() {
			v.LinkPreviewEnabled = prior.LinkPreviewEnabled
		}
	}
}

func defaultHTTPProxyDataProtection() *HTTPProxyDataProtectionModel {
	return &HTTPProxyDataProtectionModel{LogRedaction: &HTTPProxyLogRedactionModel{Headers: []types.String{}, Cookies: []types.String{}}}
}

func defaultHTTPProxyDataProtectionFields(v *HTTPProxyDataProtectionModel) {
	if v.LogRedaction == nil {
		v.LogRedaction = &HTTPProxyLogRedactionModel{}
	}
	if v.LogRedaction.Headers == nil {
		v.LogRedaction.Headers = []types.String{}
	}
	if v.LogRedaction.Cookies == nil {
		v.LogRedaction.Cookies = []types.String{}
	}
}

func defaultHTTPProxyRateLimitRule() *HTTPProxyRateLimitRuleModel {
	return &HTTPProxyRateLimitRuleModel{Enforcement: types.StringValue("BLOCK"), Rate: &HTTPProxyRateLimitRateModel{Value: types.Int64Value(10), Unit: types.StringValue("r/s")}, Burst: types.Int64Value(100)}
}

func defaultHTTPProxyRateLimitRuleFields(v *HTTPProxyRateLimitRuleModel) {
	if v.Enforcement.IsNull() || v.Enforcement.IsUnknown() {
		v.Enforcement = types.StringValue("BLOCK")
	}
	if v.Rate == nil {
		v.Rate = &HTTPProxyRateLimitRateModel{}
	}
	if v.Rate.Value.IsNull() || v.Rate.Value.IsUnknown() {
		v.Rate.Value = types.Int64Value(10)
	}
	if v.Rate.Unit.IsNull() || v.Rate.Unit.IsUnknown() {
		v.Rate.Unit = types.StringValue("r/s")
	}
	if v.Burst.IsNull() || v.Burst.IsUnknown() {
		v.Burst = types.Int64Value(100)
	}
}

func defaultHTTPProxyRateLimiting() *HTTPProxyRateLimitingModel {
	v := &HTTPProxyRateLimitingModel{Exclusions: []types.String{}}
	defaultHTTPProxyRateLimitingFields(v)
	return v
}

// disabledHTTPProxyRateLimitRule is what the API returns in the deprecated
// bySrcIp/bySrcIpAndUrl fields while BY_SESSION_COOKIE is active.
func disabledHTTPProxyRateLimitRule() *HTTPProxyRateLimitRuleModel {
	return &HTTPProxyRateLimitRuleModel{Enforcement: types.StringValue("DISABLED"), Rate: &HTTPProxyRateLimitRateModel{Value: types.Int64Value(10), Unit: types.StringValue("r/s")}, Burst: types.Int64Value(10)}
}

func cloneHTTPProxyRateLimitRule(v *HTTPProxyRateLimitRuleModel) *HTTPProxyRateLimitRuleModel {
	if v == nil {
		return nil
	}
	clone := *v
	if v.Rate != nil {
		rate := *v.Rate
		clone.Rate = &rate
	}
	return &clone
}

// defaultHTTPProxyRateLimitingFields resolves the planned rate limiting so it
// matches what the API returns:
//   - A block that only sets the deprecated by_source_ip/by_source_ip_and_url is
//     read as BY_IP with those values as overall/per_path, like the API does.
//   - strategy defaults to BY_IP and overall/per_path to the portal defaults.
//   - ip_rate_limit_multiplier is null for BY_IP and defaults to 100 for
//     BY_SESSION_COOKIE.
//   - The deprecated fields mirror overall/per_path for BY_IP and show the
//     disabled IP-based defaults for BY_SESSION_COOKIE.
func defaultHTTPProxyRateLimitingFields(v *HTTPProxyRateLimitingModel) {
	usesLegacy := v.BySourceIP != nil || v.BySourceIPAndURL != nil
	usesCurrent := !v.Strategy.IsNull() || v.Overall != nil || v.PerPath != nil || !v.IPRateLimitMultiplier.IsNull()
	if usesLegacy && !usesCurrent {
		v.Strategy = types.StringValue(httpProxyRateLimitStrategyByIP)
		v.Overall = cloneHTTPProxyRateLimitRule(v.BySourceIP)
		v.PerPath = cloneHTTPProxyRateLimitRule(v.BySourceIPAndURL)
	}
	if v.Strategy.IsNull() {
		v.Strategy = types.StringValue(httpProxyRateLimitStrategyByIP)
	}
	if v.Overall == nil {
		v.Overall = defaultHTTPProxyRateLimitRule()
	} else {
		defaultHTTPProxyRateLimitRuleFields(v.Overall)
	}
	if v.PerPath == nil {
		v.PerPath = defaultHTTPProxyRateLimitRule()
	} else {
		defaultHTTPProxyRateLimitRuleFields(v.PerPath)
	}
	switch v.Strategy.ValueString() {
	case httpProxyRateLimitStrategyBySessionCookie:
		if v.IPRateLimitMultiplier.IsNull() {
			v.IPRateLimitMultiplier = types.Int64Value(httpProxyDefaultIPRateLimitMultiplier)
		}
		v.BySourceIP = disabledHTTPProxyRateLimitRule()
		v.BySourceIPAndURL = disabledHTTPProxyRateLimitRule()
	default:
		// BY_IP. An unknown strategy (computed from another resource) is planned
		// like BY_IP for the deprecated fields, which cannot be unknown here.
		if v.Strategy.IsUnknown() {
			if v.IPRateLimitMultiplier.IsNull() {
				v.IPRateLimitMultiplier = types.Int64Unknown()
			}
		} else {
			v.IPRateLimitMultiplier = types.Int64Null()
		}
		v.BySourceIP = cloneHTTPProxyRateLimitRule(v.Overall)
		v.BySourceIPAndURL = cloneHTTPProxyRateLimitRule(v.PerPath)
	}
	if v.Exclusions == nil {
		v.Exclusions = []types.String{}
	}
}

func defaultHTTPProxyIPAccessControl() *HTTPProxyIPAccessControlModel {
	return &HTTPProxyIPAccessControlModel{DefaultPolicy: types.StringValue("ALLOW"), Rules: &HTTPProxyIPAccessControlRulesModel{IPRanges: []HTTPProxyIPRangeRuleModel{}, IPLists: []HTTPProxyIPListRuleModel{}, KnownServices: []HTTPProxyKnownServiceRuleModel{}, GeoLocations: []HTTPProxyGeoLocationRuleModel{}, ASNs: []HTTPProxyASNRuleModel{}}}
}

func defaultHTTPProxyIPAccessControlFields(v *HTTPProxyIPAccessControlModel) {
	if v.DefaultPolicy.IsNull() || v.DefaultPolicy.IsUnknown() {
		v.DefaultPolicy = types.StringValue("ALLOW")
	}
	if v.Rules == nil {
		v.Rules = &HTTPProxyIPAccessControlRulesModel{}
	}
	if v.Rules.IPRanges == nil {
		v.Rules.IPRanges = []HTTPProxyIPRangeRuleModel{}
	}
	if v.Rules.IPLists == nil {
		v.Rules.IPLists = []HTTPProxyIPListRuleModel{}
	}
	if v.Rules.KnownServices == nil {
		v.Rules.KnownServices = []HTTPProxyKnownServiceRuleModel{}
	}
	if v.Rules.GeoLocations == nil {
		v.Rules.GeoLocations = []HTTPProxyGeoLocationRuleModel{}
	}
	if v.Rules.ASNs == nil {
		v.Rules.ASNs = []HTTPProxyASNRuleModel{}
	}
	for i := range v.Rules.IPRanges {
		if v.Rules.IPRanges[i].BypassBotProtection.IsNull() {
			v.Rules.IPRanges[i].BypassBotProtection = types.BoolValue(false)
		}
	}
	for i := range v.Rules.IPLists {
		if v.Rules.IPLists[i].BypassBotProtection.IsNull() {
			v.Rules.IPLists[i].BypassBotProtection = types.BoolValue(false)
		}
	}
	for i := range v.Rules.KnownServices {
		if v.Rules.KnownServices[i].BypassBotProtection.IsNull() {
			v.Rules.KnownServices[i].BypassBotProtection = types.BoolValue(false)
		}
	}
}

func defaultHTTPProxyWAF() *HTTPProxyWAFModel {
	return &HTTPProxyWAFModel{
		Enforcement: types.StringValue("LOG"), ParanoiaLevel: types.Int64Value(1), CoreRuleSetVersion: types.StringValue(httpProxyDefaultCRSVersion), MatchedDataEnabled: types.BoolValue(false),
		SourceExclusions: &HTTPProxySourceExclusionsModel{Enabled: types.BoolValue(false), Sources: []types.String{}},
		HTTPCompliance:   &HTTPProxyHTTPComplianceModel{ParameterLimit: &HTTPProxyParameterLimitModel{Enabled: types.BoolValue(false), Limit: types.Int64Value(500)}, AllowedMethods: stringSliceToTypeValues([]string{"GET", "POST", "DELETE", "PATCH", "PUT"}), AllowedVersions: stringSliceToTypeValues([]string{"HTTP/1.0", "HTTP/1.1", "HTTP/2.0", "HTTP/2"}), ResourceConfigs: []HTTPProxyHTTPComplianceResourceConfigModel{}},
		PathExclusions:   []HTTPProxyWAFPathExclusionModel{}, CookieExclusions: []HTTPProxyWAFCookieExclusionModel{},
	}
}

func defaultHTTPProxyWAFFields(v *HTTPProxyWAFModel) {
	if v.Enforcement.IsNull() || v.Enforcement.IsUnknown() {
		v.Enforcement = types.StringValue("LOG")
	}
	if v.ParanoiaLevel.IsNull() || v.ParanoiaLevel.IsUnknown() {
		v.ParanoiaLevel = types.Int64Value(1)
	}
	if v.CoreRuleSetVersion.IsNull() || v.CoreRuleSetVersion.IsUnknown() {
		v.CoreRuleSetVersion = types.StringValue(httpProxyDefaultCRSVersion)
	}
	if v.MatchedDataEnabled.IsNull() || v.MatchedDataEnabled.IsUnknown() {
		v.MatchedDataEnabled = types.BoolValue(false)
	}
	if v.SourceExclusions == nil {
		v.SourceExclusions = &HTTPProxySourceExclusionsModel{}
	}
	if v.SourceExclusions.Enabled.IsNull() || v.SourceExclusions.Enabled.IsUnknown() {
		v.SourceExclusions.Enabled = types.BoolValue(false)
	}
	if v.SourceExclusions.Sources == nil {
		v.SourceExclusions.Sources = []types.String{}
	}
	if v.HTTPCompliance == nil {
		v.HTTPCompliance = &HTTPProxyHTTPComplianceModel{}
	}
	if v.HTTPCompliance.ParameterLimit == nil {
		v.HTTPCompliance.ParameterLimit = &HTTPProxyParameterLimitModel{}
	}
	if v.HTTPCompliance.ParameterLimit.Enabled.IsNull() || v.HTTPCompliance.ParameterLimit.Enabled.IsUnknown() {
		v.HTTPCompliance.ParameterLimit.Enabled = types.BoolValue(false)
	}
	if v.HTTPCompliance.ParameterLimit.Limit.IsNull() || v.HTTPCompliance.ParameterLimit.Limit.IsUnknown() {
		v.HTTPCompliance.ParameterLimit.Limit = types.Int64Value(500)
	}
	if v.HTTPCompliance.AllowedMethods == nil {
		v.HTTPCompliance.AllowedMethods = stringSliceToTypeValues([]string{"GET", "POST", "DELETE", "PATCH", "PUT"})
	}
	if v.HTTPCompliance.AllowedVersions == nil {
		v.HTTPCompliance.AllowedVersions = stringSliceToTypeValues([]string{"HTTP/1.0", "HTTP/1.1", "HTTP/2.0", "HTTP/2"})
	}
	if v.HTTPCompliance.ResourceConfigs == nil {
		v.HTTPCompliance.ResourceConfigs = []HTTPProxyHTTPComplianceResourceConfigModel{}
	}
	if v.PathExclusions == nil {
		v.PathExclusions = []HTTPProxyWAFPathExclusionModel{}
	}
	if v.CookieExclusions == nil {
		v.CookieExclusions = []HTTPProxyWAFCookieExclusionModel{}
	}
}

func (r *HTTPProxyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data HTTPProxyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tc, err := r.client.CreateHTTPProxy(ctx, mapHTTPProxyModelToCreateRequest(data))
	if err != nil {
		if addFrontendBindingConflictDiagnostic(&resp.Diagnostics, err, "create", "HTTP Proxy", "baffinbay_http_proxy", data.Name.ValueString(), httpProxyFrontendBindingDescription(data)) {
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create HTTP Proxy traffic config, got error: %s", err))
		return
	}
	data.ID = types.StringValue(tc.Data.ID)
	if err := r.client.WaitForTrafficConfigRollout(ctx, tc.Data.ID, tc.Data.ActiveRolloutID()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to wait for HTTP Proxy traffic config create, got error: %s", err))
		return
	}
	data, err = r.readHTTPProxy(ctx, data)
	if err != nil {
		addHTTPProxyReadDiagnostic(&resp.Diagnostics, data.ID.ValueString(), err, "after create")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *HTTPProxyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data HTTPProxyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	data, err := r.readHTTPProxy(ctx, data)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		addHTTPProxyReadDiagnostic(&resp.Diagnostics, data.ID.ValueString(), err, "")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *HTTPProxyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data HTTPProxyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Safety net: never send an update without cachePolicy, because PUT would reset it to DISABLED.
	if err := r.resolveHTTPProxyCachePolicy(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read the current cache policy of HTTP Proxy traffic config %q, got error: %s", data.ID.ValueString(), err))
		return
	}
	tc, err := r.client.UpdateHTTPProxy(ctx, data.ID.ValueString(), mapHTTPProxyModelToUpdateRequest(data))
	if err != nil {
		if addFrontendBindingConflictDiagnostic(&resp.Diagnostics, err, "update", "HTTP Proxy", "baffinbay_http_proxy", data.Name.ValueString(), httpProxyFrontendBindingDescription(data)) {
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update HTTP Proxy traffic config, got error: %s", err))
		return
	}
	if err := r.client.WaitForTrafficConfigRollout(ctx, data.ID.ValueString(), tc.Data.ActiveRolloutID()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to wait for HTTP Proxy traffic config update, got error: %s", err))
		return
	}
	data, err = r.readHTTPProxy(ctx, data)
	if err != nil {
		addHTTPProxyReadDiagnostic(&resp.Diagnostics, data.ID.ValueString(), err, "after update")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *HTTPProxyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data HTTPProxyResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	undeploy := func(ctx context.Context) (string, error) {
		current, err := r.readHTTPProxy(ctx, data)
		if err != nil {
			return "", err
		}
		current.DeploymentState = types.StringValue("UNDEPLOYED")
		tc, err := r.client.UpdateHTTPProxy(ctx, current.ID.ValueString(), mapHTTPProxyModelToUpdateRequest(current))
		if err != nil {
			return "", err
		}
		return tc.Data.ActiveRolloutID(), nil
	}

	deleteTrafficConfigResource(
		ctx,
		resp,
		r.client,
		"HTTP Proxy",
		data.ID.ValueString(),
		func(tc *client.TrafficConfigResponse) bool { return tc.Data.Type == httpProxyTrafficConfigType },
		undeploy,
		addHTTPProxyReadDiagnostic,
	)
}

func (r *HTTPProxyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *HTTPProxyResource) readHTTPProxy(ctx context.Context, prior HTTPProxyResourceModel) (HTTPProxyResourceModel, error) {
	tc, err := r.client.GetHTTPProxy(ctx, prior.ID.ValueString())
	if err != nil {
		return prior, err
	}
	if tc.Data.Type != httpProxyTrafficConfigType {
		return prior, trafficConfigTypeMismatchError{ID: prior.ID.ValueString(), GotType: tc.Data.Type, WantType: httpProxyTrafficConfigType}
	}
	return mapHTTPProxyResponseToModel(tc, prior), nil
}

func addHTTPProxyReadDiagnostic(diags errorDiagnostics, id string, err error, context string) {
	if _, ok := err.(trafficConfigTypeMismatchError); ok {
		diags.AddError("Traffic Config Type Mismatch", fmt.Sprintf("Unable to read HTTP Proxy traffic config %q%s: %s. Import or reference a traffic config with API type %q.", id, readContextSuffix(context), err, httpProxyTrafficConfigType))
		return
	}
	diags.AddError("Client Error", fmt.Sprintf("Unable to read HTTP Proxy traffic config %q%s, got error: %s", id, readContextSuffix(context), err))
}

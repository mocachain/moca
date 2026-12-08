package config

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"time"

	"github.com/spf13/viper"

	"github.com/cometbft/cometbft/libs/strings"

	errorsmod "cosmossdk.io/errors"
	"github.com/cosmos/cosmos-sdk/server/config"
	errortypes "github.com/cosmos/cosmos-sdk/types/errors"
)

const (
	// ServerStartTime defines the time duration that the server need to stay running after startup
	// for the startup be considered successful
	ServerStartTime = 5 * time.Second

	// DefaultGRPCAddress is the default address the gRPC server binds to.
	DefaultGRPCAddress = "0.0.0.0:9900"

	// DefaultJSONRPCAddress is the default address the JSON-RPC server binds to.
	DefaultJSONRPCAddress = "127.0.0.1:8545"

	// DefaultJSONRPCWsAddress is the default address the JSON-RPC WebSocket server binds to.
	DefaultJSONRPCWsAddress = "127.0.0.1:8546"

	// DefaultJsonRPCMetricsAddress is the default address the JSON-RPC Metrics server binds to.
	DefaultJSONRPCMetricsAddress = "127.0.0.1:6065"

	// DefaultEVMTracer is the default vm.Tracer type
	DefaultEVMTracer = ""

	// DefaultMaxTxGasWanted is the default gas wanted for each eth tx returned in ante handler in check tx mode
	DefaultMaxTxGasWanted = 0

	// DefaultGasCap is the default cap on gas that can be used in eth_call/estimateGas
	DefaultGasCap uint64 = 25000000

	// DefaultFilterCap is the default cap for total number of filters that can be created
	DefaultFilterCap int32 = 200

	// DefaultFeeHistoryCap is the default cap for total number of blocks that can be fetched
	DefaultFeeHistoryCap int32 = 100

	// DefaultLogsCap is the default cap of results returned from single 'eth_getLogs' query
	// Reduced from 10000 to 5000 to prevent memory issues
	DefaultLogsCap int32 = 5000

	// DefaultBlockRangeCap is the default cap of block range allowed for 'eth_getLogs' query
	// Reduced from 10000 to 2000 to prevent long-running queries
	DefaultBlockRangeCap int32 = 2000

	// DefaultEVMTimeout is the default timeout for eth_call
	DefaultEVMTimeout = 5 * time.Second

	// DefaultTxFeeCap is the default tx-fee cap for sending a transaction
	DefaultTxFeeCap float64 = 1.0

	// DefaultHTTPTimeout is the default read/write timeout of the http json-rpc server
	DefaultHTTPTimeout = 30 * time.Second

	// DefaultHTTPIdleTimeout is the default idle timeout of the http json-rpc server
	DefaultHTTPIdleTimeout = 120 * time.Second

	// DefaultAllowUnprotectedTxs value is false
	DefaultAllowUnprotectedTxs = false

	// DefaultMaxOpenConnections represents the amount of open connections (unlimited = 0)
	DefaultMaxOpenConnections = 0

	// DefaultEnableProfiling is the default for the profiling endpoints in the
	// debug JSON-RPC namespace; SHOULD NOT be enabled on publicly exposed nodes
	DefaultEnableProfiling = false

	// DefaultEnableCustomJSTracers is the default for JavaScript tracer code in
	// trace requests; SHOULD NOT be enabled on publicly exposed nodes
	DefaultEnableCustomJSTracers = false

	// DefaultAllowInsecureUnlock is the default for keyring-backed account RPCs
	// (eth_accounts, eth_sendTransaction, personal_*); mirrors cosmos/evm.
	// Public nodes SHOULD set this to false.
	DefaultAllowInsecureUnlock = true

	// DefaultBatchRequestLimit is the default maximum number of calls in a
	// single JSON-RPC batch request (0 = unlimited); mirrors cosmos/evm & geth
	DefaultBatchRequestLimit = 1000

	// DefaultBatchResponseMaxSize is the default maximum size in bytes of a
	// JSON-RPC batch response (0 = unlimited); mirrors cosmos/evm & geth
	DefaultBatchResponseMaxSize = 25 * 1000 * 1000
)

var evmTracers = []string{"json", "markdown", "struct", "access_list"}

// GetDefaultWSOrigins returns the default allowed Origin headers for WebSocket
// (eth_subscribe) connections. Non-browser clients (no Origin header) are always
// allowed; browser clients served from other origins must be listed explicitly.
func GetDefaultWSOrigins() []string {
	return []string{"127.0.0.1", "localhost"}
}

// Config defines the server's top level configuration. It includes the default app config
// from the SDK as well as the EVM configuration to enable the JSON-RPC APIs.
type AppConfig struct {
	config.Config

	EVM          EVMConfig          `mapstructure:"evm"`
	JSONRPC      JSONRPCConfig      `mapstructure:"json-rpc"`
	TLS          TLSConfig          `mapstructure:"tls"`
	PaymentCheck PaymentCheckConfig `mapstructure:"payment-check"`

	// Hardforks is a mapping from block height -> hardfork entry (name + optional info).
	// Intended for operator-managed / localnet / emergency upgrades when governance is unavailable.
	//
	// TOML example (inline table syntax):
	// [hardforks]
	// "1200" = { name = "testnet-gov-param-fix", info = '{"binaries":{...}}' }
	// "5000" = { name = "another-upgrade" }
	Hardforks map[string]HardforkEntry `mapstructure:"hardforks"`
}

// EVMConfig defines the application configuration values for the EVM.
type EVMConfig struct {
	// Tracer defines vm.Tracer type that the EVM will use if the node is run in
	// trace mode. Default: 'json'.
	Tracer string `mapstructure:"tracer"`
	// MaxTxGasWanted defines the gas wanted for each eth tx returned in ante handler in check tx mode.
	MaxTxGasWanted uint64 `mapstructure:"max-tx-gas-wanted"`
	// EVMChainID is the EIP-155 EVM chain ID baked into the cosmos/evm keeper.
	EVMChainID uint64 `mapstructure:"evm-chain-id"`
}

// JSONRPCConfig defines configuration for the EVM RPC server.
type JSONRPCConfig struct {
	// API defines a list of JSON-RPC namespaces that should be enabled
	API []string `mapstructure:"api"`
	// Address defines the HTTP server to listen on
	Address string `mapstructure:"address"`
	// WsAddress defines the WebSocket server to listen on
	WsAddress string `mapstructure:"ws-address"`
	// GasCap is the global gas cap for eth-call variants.
	GasCap uint64 `mapstructure:"gas-cap"`
	// EVMTimeout is the global timeout for eth-call.
	EVMTimeout time.Duration `mapstructure:"evm-timeout"`
	// TxFeeCap is the global tx-fee cap for send transaction
	TxFeeCap float64 `mapstructure:"txfee-cap"`
	// FilterCap is the global cap for total number of filters that can be created.
	FilterCap int32 `mapstructure:"filter-cap"`
	// FeeHistoryCap is the global cap for total number of blocks that can be fetched
	FeeHistoryCap int32 `mapstructure:"feehistory-cap"`
	// Enable defines if the EVM RPC server should be enabled.
	Enable bool `mapstructure:"enable"`
	// LogsCap defines the max number of results can be returned from single `eth_getLogs` query.
	LogsCap int32 `mapstructure:"logs-cap"`
	// BlockRangeCap defines the max block range allowed for `eth_getLogs` query.
	BlockRangeCap int32 `mapstructure:"block-range-cap"`
	// HTTPTimeout is the read/write timeout of http json-rpc server.
	HTTPTimeout time.Duration `mapstructure:"http-timeout"`
	// HTTPIdleTimeout is the idle timeout of http json-rpc server.
	HTTPIdleTimeout time.Duration `mapstructure:"http-idle-timeout"`
	// AllowUnprotectedTxs restricts unprotected (non EIP155 signed) transactions to be submitted via
	// the node's RPC when global parameter is disabled.
	AllowUnprotectedTxs bool `mapstructure:"allow-unprotected-txs"`
	// MaxOpenConnections sets the maximum number of simultaneous connections
	// for the server listener.
	MaxOpenConnections int `mapstructure:"max-open-connections"`
	// EnableIndexer defines if enable the custom indexer service.
	EnableIndexer bool `mapstructure:"enable-indexer"`
	// MetricsAddress defines the metrics server to listen on
	MetricsAddress string `mapstructure:"metrics-address"`
	// WSOrigins defines the allowed Origin headers for WebSocket (eth_subscribe)
	// connections; non-browser clients (no Origin header) are always allowed.
	WSOrigins []string `mapstructure:"ws-origins"`
	// EnableProfiling enables the profiling endpoints in the debug JSON-RPC
	// namespace. SHOULD NOT be enabled on publicly exposed nodes.
	EnableProfiling bool `mapstructure:"enable-profiling"`
	// EnableCustomJSTracers lets trace requests supply JavaScript tracer code.
	// SHOULD NOT be enabled on publicly exposed nodes.
	EnableCustomJSTracers bool `mapstructure:"enable-custom-js-tracers"`
	// AllowInsecureUnlock enables keyring-backed account RPCs
	// (eth_accounts, eth_sendTransaction, personal_*). Public nodes SHOULD
	// set this to false.
	AllowInsecureUnlock bool `mapstructure:"allow-insecure-unlock"`
	// BatchRequestLimit is the maximum number of calls in a single JSON-RPC
	// batch request (0 = unlimited).
	BatchRequestLimit int `mapstructure:"batch-request-limit"`
	// BatchResponseMaxSize is the maximum size in bytes of a JSON-RPC batch
	// response (0 = unlimited).
	BatchResponseMaxSize int `mapstructure:"batch-response-max-size"`
}

// TLSConfig defines the certificate and matching private key for the server.
type TLSConfig struct {
	// CertificatePath the file path for the certificate .pem file
	CertificatePath string `mapstructure:"certificate-path"`
	// KeyPath the file path for the key .pem file
	KeyPath string `mapstructure:"key-path"`
}

type PaymentCheckConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	Interval uint32 `mapstructure:"interval"`
}

// HardforkEntry defines a single hardfork configuration with upgrade name and optional info.
type HardforkEntry struct {
	// Name is the upgrade plan name (required)
	Name string `mapstructure:"name"`
	// Info is optional application-specific upgrade info (e.g. for Cosmovisor)
	Info string `mapstructure:"info"`
}

func NewDefaultAppConfig(denom string) *AppConfig {
	srvCfg := config.DefaultConfig()
	// The SDK's default minimum gas price is set to "" (empty value) inside
	// app.toml. If left empty by validators, the node will halt on startup.
	// However, the chain developer can set a default app.toml value for their
	// validators here.
	//
	// In summary:
	// - if you leave srvCfg.MinGasPrices = "", all validators MUST tweak their
	//   own app.toml config,
	// - if you set srvCfg.MinGasPrices non-empty, validators CAN tweak their
	//   own app.toml to override, or use this default value.
	//
	// In simapp, we set the min gas prices to 0.
	if denom != "" {
		srvCfg.MinGasPrices = "5000000000" + denom // 5gei
	}

	return &AppConfig{
		Config:       *srvCfg,
		EVM:          *DefaultEVMConfig(),
		JSONRPC:      *DefaultJSONRPCConfig(),
		TLS:          *DefaultTLSConfig(),
		PaymentCheck: *DefaultPaymentCheckConfig(),
		Hardforks:    map[string]HardforkEntry{},
	}
}

// AppConfig helps to override default appConfig template and configs.
// return "", nil if no custom configuration is required for the application.
func NewAppConfig(denom string) (string, interface{}) {
	// Optionally allow the chain developer to overwrite the SDK's default
	// server config.
	srvCfg := config.DefaultConfig()

	// The SDK's default minimum gas price is set to "" (empty value) inside
	// app.toml. If left empty by validators, the node will halt on startup.
	// However, the chain developer can set a default app.toml value for their
	// validators here.
	//
	// In summary:
	// - if you leave srvCfg.MinGasPrices = "", all validators MUST tweak their
	//   own app.toml config,
	// - if you set srvCfg.MinGasPrices non-empty, validators CAN tweak their
	//   own app.toml to override, or use this default value.
	//
	// In evmos, we set the min gas prices to 0.
	if denom != "" {
		srvCfg.MinGasPrices = "0" + denom
	}

	customAppConfig := AppConfig{
		Config:       *srvCfg,
		EVM:          *DefaultEVMConfig(),
		JSONRPC:      *DefaultJSONRPCConfig(),
		TLS:          *DefaultTLSConfig(),
		PaymentCheck: *DefaultPaymentCheckConfig(),
		Hardforks:    map[string]HardforkEntry{},
	}

	customAppTemplate := config.DefaultConfigTemplate + DefaultConfigTemplate + DefaultCustomAppTemplate

	return customAppTemplate, customAppConfig
}

// DefaultConfig returns server's default configuration.
func DefaultConfig() *AppConfig {
	return &AppConfig{
		Config:       *config.DefaultConfig(),
		EVM:          *DefaultEVMConfig(),
		JSONRPC:      *DefaultJSONRPCConfig(),
		TLS:          *DefaultTLSConfig(),
		PaymentCheck: *DefaultPaymentCheckConfig(),
		Hardforks:    map[string]HardforkEntry{},
	}
}

// DefaultEVMConfig returns the default EVM configuration
func DefaultEVMConfig() *EVMConfig {
	return &EVMConfig{
		Tracer:         DefaultEVMTracer,
		MaxTxGasWanted: DefaultMaxTxGasWanted,
		EVMChainID:     0,
	}
}

func (c EVMConfig) Validate() error {
	if c.Tracer != "" && !strings.StringInSlice(c.Tracer, evmTracers) {
	}

	return nil
}

// GetDefaultAPINamespaces returns the default list of JSON-RPC namespaces that should be enabled
func GetDefaultAPINamespaces() []string {
	return []string{"eth", "net", "web3"}
}

// GetAPINamespaces returns the all the available JSON-RPC API namespaces.
func GetAPINamespaces() []string {
	return []string{"web3", "eth", "personal", "net", "txpool", "debug", "miner"}
}

// DefaultJSONRPCConfig returns an EVM config with the JSON-RPC API enabled by default
func DefaultJSONRPCConfig() *JSONRPCConfig {
	return &JSONRPCConfig{
		Enable:                true,
		API:                   GetDefaultAPINamespaces(),
		Address:               DefaultJSONRPCAddress,
		WsAddress:             DefaultJSONRPCWsAddress,
		GasCap:                DefaultGasCap,
		EVMTimeout:            DefaultEVMTimeout,
		TxFeeCap:              DefaultTxFeeCap,
		FilterCap:             DefaultFilterCap,
		FeeHistoryCap:         DefaultFeeHistoryCap,
		BlockRangeCap:         DefaultBlockRangeCap,
		LogsCap:               DefaultLogsCap,
		HTTPTimeout:           DefaultHTTPTimeout,
		HTTPIdleTimeout:       DefaultHTTPIdleTimeout,
		AllowUnprotectedTxs:   DefaultAllowUnprotectedTxs,
		MaxOpenConnections:    DefaultMaxOpenConnections,
		EnableIndexer:         false,
		MetricsAddress:        DefaultJSONRPCMetricsAddress,
		WSOrigins:             GetDefaultWSOrigins(),
		EnableProfiling:       DefaultEnableProfiling,
		EnableCustomJSTracers: DefaultEnableCustomJSTracers,
		AllowInsecureUnlock:   DefaultAllowInsecureUnlock,
		BatchRequestLimit:     DefaultBatchRequestLimit,
		BatchResponseMaxSize:  DefaultBatchResponseMaxSize,
	}
}

// Validate returns an error if the JSON-RPC configuration fields are invalid.
func (c JSONRPCConfig) Validate() error {
	if c.Enable && len(c.API) == 0 {
		return errors.New("cannot enable JSON-RPC without defining any API namespace")
	}

	if c.FilterCap < 0 {
		return errors.New("JSON-RPC filter-cap cannot be negative")
	}

	if c.FeeHistoryCap <= 0 {
		return errors.New("JSON-RPC feehistory-cap cannot be negative or 0")
	}

	if c.TxFeeCap < 0 {
		return errors.New("JSON-RPC tx fee cap cannot be negative")
	}

	if c.EVMTimeout < 0 {
		return errors.New("JSON-RPC EVM timeout duration cannot be negative")
	}

	if c.LogsCap < 0 {
		return errors.New("JSON-RPC logs cap cannot be negative")
	}

	if c.BlockRangeCap < 0 {
		return errors.New("JSON-RPC block range cap cannot be negative")
	}

	if c.HTTPTimeout < 0 {
		return errors.New("JSON-RPC HTTP timeout duration cannot be negative")
	}

	if c.HTTPIdleTimeout < 0 {
		return errors.New("JSON-RPC HTTP idle timeout duration cannot be negative")
	}

	// check for duplicates
	seenAPIs := make(map[string]bool)
	for _, api := range c.API {
		if seenAPIs[api] {
			return fmt.Errorf("repeated API namespace '%s'", api)
		}

		seenAPIs[api] = true
	}

	return nil
}

// DefaultTLSConfig returns the default TLS configuration
func DefaultTLSConfig() *TLSConfig {
	return &TLSConfig{
		CertificatePath: "",
		KeyPath:         "",
	}
}

// Validate returns an error if the TLS certificate and key file extensions are invalid.
func (c TLSConfig) Validate() error {
	certExt := path.Ext(c.CertificatePath)

	if c.CertificatePath != "" && certExt != ".pem" {
		return fmt.Errorf("invalid extension %s for certificate path %s, expected '.pem'", certExt, c.CertificatePath)
	}

	keyExt := path.Ext(c.KeyPath)

	if c.KeyPath != "" && keyExt != ".pem" {
		return fmt.Errorf("invalid extension %s for key path %s, expected '.pem'", keyExt, c.KeyPath)
	}

	return nil
}

// DefaultPaymentCheckConfig returns the default PaymentCheckConfig configuration
func DefaultPaymentCheckConfig() *PaymentCheckConfig {
	return &PaymentCheckConfig{
		Enabled:  false,
		Interval: 100,
	}
}

func (c PaymentCheckConfig) Validate() error {
	return nil
}

// GetConfig returns a fully parsed Config object.
func GetConfig(v *viper.Viper) (AppConfig, error) {
	cfg, err := config.GetConfig(v)
	if err != nil {
		return AppConfig{}, err
	}

	return AppConfig{
		Config: cfg,
		EVM: EVMConfig{
			Tracer:         v.GetString("evm.tracer"),
			MaxTxGasWanted: v.GetUint64("evm.max-tx-gas-wanted"),
			EVMChainID:     v.GetUint64("evm.evm-chain-id"),
		},
		JSONRPC: JSONRPCConfig{
			Enable:                v.GetBool("json-rpc.enable"),
			API:                   v.GetStringSlice("json-rpc.api"),
			Address:               v.GetString("json-rpc.address"),
			WsAddress:             v.GetString("json-rpc.ws-address"),
			GasCap:                v.GetUint64("json-rpc.gas-cap"),
			FilterCap:             v.GetInt32("json-rpc.filter-cap"),
			FeeHistoryCap:         v.GetInt32("json-rpc.feehistory-cap"),
			TxFeeCap:              v.GetFloat64("json-rpc.txfee-cap"),
			EVMTimeout:            v.GetDuration("json-rpc.evm-timeout"),
			LogsCap:               v.GetInt32("json-rpc.logs-cap"),
			BlockRangeCap:         v.GetInt32("json-rpc.block-range-cap"),
			HTTPTimeout:           v.GetDuration("json-rpc.http-timeout"),
			HTTPIdleTimeout:       v.GetDuration("json-rpc.http-idle-timeout"),
			MaxOpenConnections:    v.GetInt("json-rpc.max-open-connections"),
			EnableIndexer:         v.GetBool("json-rpc.enable-indexer"),
			AllowUnprotectedTxs:   v.GetBool("json-rpc.allow-unprotected-txs"),
			MetricsAddress:        v.GetString("json-rpc.metrics-address"),
			WSOrigins:             v.GetStringSlice("json-rpc.ws-origins"),
			EnableProfiling:       v.GetBool("json-rpc.enable-profiling"),
			EnableCustomJSTracers: v.GetBool("json-rpc.enable-custom-js-tracers"),
			AllowInsecureUnlock:   v.GetBool("json-rpc.allow-insecure-unlock"),
			BatchRequestLimit:     v.GetInt("json-rpc.batch-request-limit"),
			BatchResponseMaxSize:  v.GetInt("json-rpc.batch-response-max-size"),
		},
		TLS: TLSConfig{
			CertificatePath: v.GetString("tls.certificate-path"),
			KeyPath:         v.GetString("tls.key-path"),
		},
		PaymentCheck: PaymentCheckConfig{
			Enabled:  v.GetBool("payment-check.enabled"),
			Interval: v.GetUint32("payment-check.interval"),
		},

		Hardforks: parseHardforks(v),
	}, nil
}

// parseHardforks returns mapping: height -> HardforkEntry.
func parseHardforks(v *viper.Viper) map[string]HardforkEntry {
	result := make(map[string]HardforkEntry)
	err := v.UnmarshalKey("hardforks", &result)
	if err != nil {
		panic(fmt.Errorf("failed to unmarshal hardforks: %w", err))
	}
	return result
}

// ParseConfig retrieves the default environment configuration for the
// application.
func ParseConfig(v *viper.Viper) (*AppConfig, error) {
	conf := DefaultConfig()
	err := v.Unmarshal(conf)

	return conf, err
}

// ValidateBasic returns an error any of the application configuration fields are invalid
func (c AppConfig) ValidateBasic() error {
	if err := c.EVM.Validate(); err != nil {
		return errorsmod.Wrapf(errortypes.ErrAppConfig, "invalid evm config value: %s", err.Error())
	}

	if err := c.JSONRPC.Validate(); err != nil {
		return errorsmod.Wrapf(errortypes.ErrAppConfig, "invalid json-rpc config value: %s", err.Error())
	}

	if err := c.TLS.Validate(); err != nil {
		return errorsmod.Wrapf(errortypes.ErrAppConfig, "invalid tls config value: %s", err.Error())
	}

	if err := c.PaymentCheck.Validate(); err != nil {
		return errorsmod.Wrapf(errortypes.ErrAppConfig, "invalid paymentcheck config value: %s", err.Error())
	}

	for heightStr, entry := range c.Hardforks {
		if entry.Name == "" {
			return errorsmod.Wrapf(errortypes.ErrAppConfig, "invalid hardfork config: plan name cannot be empty for height %q", heightStr)
		}
		height, err := strconv.ParseInt(heightStr, 10, 64)
		if err != nil || height <= 0 {
			return errorsmod.Wrapf(errortypes.ErrAppConfig, "invalid hardfork config: height %q must be a positive integer", heightStr)
		}
	}

	return c.Config.ValidateBasic()
}

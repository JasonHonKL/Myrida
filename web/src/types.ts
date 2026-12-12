// Types mirror the Go JSON payloads exactly. Domain structs have no json tags
// (PascalCase), while API/quant structs are explicitly snake_case. Decimals are
// serialized as strings by shopspring/decimal.

export type Decimal = string | number
export type AccountType = 'BANK' | 'BROKER'
export type TimeRange = '1W' | '1M' | '1Y' | '2Y' | '5Y' | 'ALL'

export interface HealthResponse {
  status: string
  version: string
  db_path: string
  base_currency: string
  server_time: string
}

export interface Account {
  ID: number
  Name: string
  Type: AccountType
  Currency: string
  CashBalance: Decimal
  UpdatedAt: string
}

export interface Holding {
  ID: number
  AccountID: number
  Symbol: string
  Shares: Decimal
  AvgCost: Decimal | null
  UpdatedAt: string
}

export interface WatchlistItem {
  Symbol: string
  Name: string
  AddedAt: string
}

export interface QuantStrategy {
  ID: number
  Name: string
  Description: string
  EntryRule: string
  ExitRule: string
  StopLossPct: number
  TakeProfitPct: number
  FeeBps: number
  InitialCapital: number
  IsBuiltin: boolean
}

export interface AccountValuation {
  Account: Account
  CashBase: Decimal
  InvestedBase: Decimal
  TotalBase: Decimal
  DayChange: Decimal
  WeightPct: Decimal
}

export interface HoldingRow {
  HoldingID: number
  AccountID: number
  AccountName: string
  LotCount: number
  Symbol: string
  Name: string
  QuoteCurrency: string
  Shares: Decimal
  AvgCost: Decimal | null
  PartialCostInfo: boolean
  LatestPrice: Decimal
  HasQuote: boolean
  ValueBase: Decimal
  DayChangeBase: Decimal
  DayChangePct: Decimal
  WeightNetWorth: Decimal
  WeightInvested: Decimal
  UnrealizedPL: Decimal | null
  UnrealizedPLPct: Decimal | null
}

export interface PortfolioSummary {
  BaseCurrency: string
  FilterAccountID: number
  FilterName: string
  TotalNetWorth: Decimal
  TotalCash: Decimal
  TotalInvested: Decimal
  CashPct: Decimal
  InvestedPct: Decimal
  DayChangeBase: Decimal
  DayChangePct: Decimal
  TotalUnrealPL: Decimal | null
  TotalUnrealPLPct: Decimal | null
  Accounts: AccountValuation[]
  Holdings: HoldingRow[]
  ScopedCashBase: Decimal
  ScopedTotalBase: Decimal
  LastQuoteTime: string | null
}

export interface HistoryPoint {
  Date: string
  DateStr: string
  Value: Decimal
  Estimated: boolean
}

export interface HistorySeries {
  Range: TimeRange
  Points: HistoryPoint[]
  FirstSnapshotDate: string
  HasEstimated: boolean
  StartValue: Decimal
  EndValue: Decimal
  ChangeBase: Decimal
  ChangePct: Decimal
}

export interface PortfolioRiskMetrics {
  has_data: boolean
  sample_days: number
  beta_spy: number
  corr_spy: number
  has_benchmark: boolean
  annual_vol_pct: number
  sharpe_ratio: number
  sortino_ratio: number
  max_drawdown_1y_pct: number
  var_95_daily_pct: number
  var_95_daily_base: number
  cvar_95_daily_pct: number
  cvar_95_daily_base: number
  top_holding_symbol: string
  top_holding_pct: number
  top3_concentration_pct: number
  effective_positions: number
  avg_pairwise_corr: number
  risk_regime: string
}

export interface RiskContribution {
  symbol: string
  name: string
  weight_pct: number
  value_base: number
  ann_vol_pct: number
  beta_spy: number
  corr_spy: number
  risk_contribution_pct: number
  risk_contribution_base: number
  adv_base: number
  days_to_liquidate: number
}

export interface FactorShock {
  factor: string
  shock_pct: number
}

export interface StressScenario {
  name: string
  description: string
  shocks: FactorShock[]
  estimated_pnl_pct: number
  estimated_pnl_base: number
}

export interface RiskDay {
  date: string
  return_pct: number
  pnl_base: number
}

export interface FactorPnL {
  factor: string
  beta: number
  factor_return_pct: number
  contribution_pct: number
  contribution_base: number
}

export interface FactorPnLAttribution {
  has_data: boolean
  total_pnl_pct: number
  total_pnl_base: number
  explained_pct: number
  explained_base: number
  residual_pct: number
  residual_base: number
  factors: FactorPnL[]
}

export interface RiskAnalytics {
  has_data: boolean
  sample_days: number
  ex_ante_vol_pct: number
  tracking_error_pct: number
  worst_day_pct: number
  worst_day_date: string
  worst_day_base: number
  best_day_pct: number
  best_day_date: string
  best_day_base: number
  factor_betas: Record<string, number>
  factor_names: string[]
  contributions: RiskContribution[]
  correlation_symbols: string[]
  correlation_matrix: number[][]
  scenarios: StressScenario[]
  worst_days: RiskDay[]
  factor_pnl: FactorPnLAttribution
}

export type AlertCondition = 'ABOVE' | 'BELOW'
export type AlertStatus = 'ARMED' | 'TRIGGERED' | 'DISABLED'

export interface PriceAlert {
  id: number
  symbol: string
  condition: AlertCondition
  target: Decimal
  note: string
  status: AlertStatus
  created_at: string
  triggered_at?: string | null
  triggered_price?: Decimal | null
  last_price?: Decimal | null
}

export interface MarketTapeItem {
  symbol: string
  label: string
  price: number
  day_change_pct: number
  has_quote: boolean
}

export interface ScreenerRow {
  Symbol: string
  Name: string
  Category: string
  Watchlisted: boolean
  HasData: boolean
  HasRSI: boolean
  HasSMA20: boolean
  HasSMA50: boolean
  Price: number
  DayChangePct: number
  Return1MPct: number
  Return3MPct: number
  RSI14: number
  SMA20: number
  SMA50: number
  TrendLabel: string
  Sharpe1Y: number
  AnnualVolPct: number
  MaxDrawdownPct: number
  StratRetPct: number
  StratSharpe: number
  SignalRank: number
  StrategySignal: string
  QuantScore: number
  Verdict: string
  Sparkline: string
  Reasons: string[]
}

export interface EquityPoint {
  Date: string
  DateStr: string
  Equity: number
  Benchmark: number
  Drawdown: number
}

export interface TradeRecord {
  EntryDate: string
  ExitDate: string
  BarsHeld: number
  EntryPrice: number
  ExitPrice: number
  Shares: number
  ReturnPct: number
  NetPnL: number
  Reason: string
  IsOpen: boolean
}

export interface BacktestResult {
  Symbol: string
  Strategy: QuantStrategy
  Range: TimeRange
  StartDate: string
  EndDate: string
  BarCount: number
  InitialCapital: number
  FinalEquity: number
  BenchmarkFinal: number
  NetProfit: number
  TotalReturnPct: number
  BenchmarkReturnPct: number
  AlphaPct: number
  CAGRPct: number
  BenchmarkCAGRPct: number
  SharpeRatio: number
  BenchmarkSharpe: number
  SortinoRatio: number
  CalmarRatio: number
  MaxDrawdownPct: number
  BenchmarkMaxDDPct: number
  MaxDDDurationDays: number
  AnnualVolPct: number
  ExposurePct: number
  TotalTrades: number
  WinCount: number
  LossCount: number
  WinRatePct: number
  ProfitFactor: number
  AvgTradePct: number
  BestTradePct: number
  WorstTradePct: number
  PayoffRatio: number
  ExpectancyPct: number
  KellyPct: number
  UlcerIndex: number
  MaxConsecWins: number
  MaxConsecLosses: number
  InSampleSharpe: number
  OutOfSampleSharpe: number
  OutOfSampleRetPct: number
  CurrentSignal: string
  Curve: EquityPoint[]
  Trades: TradeRecord[]
}

export interface OHLCVBar {
  Date: string
  Time: string
  Open: number
  High: number
  Low: number
  Close: number
  Volume: number
}

export interface StrategyMatrixRow {
  strategy_id: number
  strategy_name: string
  live_signal: string
  signal_rank: number
  return_1y_pct: number
  sharpe_1y: number
  max_dd_pct: number
  win_rate_pct: number
  trades: number
}

export interface SecurityDeepDive {
  symbol: string
  name: string
  currency: string
  watchlisted: boolean
  has_data: boolean
  range: TimeRange
  price: number
  prev_close: number
  day_change: number
  day_change_pct: number
  open: number
  high: number
  low: number
  volume: number
  avg_volume_20: number
  relative_vol: number
  low_52w: number
  high_52w: number
  pct_in_52w: number
  ret_5d: number
  ret_1m: number
  ret_3m: number
  ret_6m: number
  ret_1y: number
  has_3m: boolean
  has_6m: boolean
  has_1y: boolean
  ema_12: number
  sma_20: number
  sma_50: number
  sma_200: number
  has_sma_50: boolean
  has_sma_200: boolean
  dist_sma_20_pct: number
  dist_sma_50_pct: number
  dist_sma_200_pct: number
  rsi_14: number
  has_rsi: boolean
  macd: number
  macd_signal: number
  macd_hist: number
  has_macd: boolean
  bb_upper: number
  bb_mid: number
  bb_lower: number
  bb_percent_b: number
  has_bb: boolean
  atr_14: number
  atr_14_pct: number
  ann_vol_20d: number
  ann_vol_1y: number
  sharpe_1y: number
  sortino_1y: number
  max_dd_1y: number
  trend_regime: string
  consensus_verdict: string
  bullish_count: number
  total_strategies: number
  strategy_matrix: StrategyMatrixRow[]
  chart_bars: OHLCVBar[]
  chart_sma_20: number[]
}

export interface WorkspaceResponse {
  version: string
  server_addr: string
  db_path: string
  base_currency: string
  theme: string
  weight_mode: string
  chart_style: string
  onboarded: boolean
  refreshing: boolean
  offline_err: string
  last_sync_at: string | null
  market_tape: MarketTapeItem[]
  accounts: Account[]
  holdings: Holding[]
  watchlist: Record<string, WatchlistItem>
  strategies: QuantStrategy[]
  active_strategy_id: number
  global_summary: PortfolioSummary
  scoped_summary: PortfolioSummary
  global_history: HistorySeries
  scoped_history: HistorySeries
  portfolio_risk: PortfolioRiskMetrics
  risk_analytics: RiskAnalytics
  holding_sparklines: Record<string, string>
  screener_rows: ScreenerRow[]
  backtest: BacktestResult | null
  backtest_err: string
  security_detail: SecurityDeepDive | null
  price_alerts: PriceAlert[]
}

export interface NewsItem {
  id: string
  title: string
  link: string
  source: string
  published_at: string
  summary: string
  tickers?: string[]
}

export interface NewsResponse {
  items: NewsItem[]
  fetched_at: string
  source: string
  cached: boolean
}

export interface TickerMatch {
  Symbol: string
  Name: string
  Exchange: string
  Type: string
  Category: string
}

export interface AgentStatus {
  available: boolean
  version: string
  agent: string
  mode: string
  work_dir: string
  error?: string
}

export interface AgentDone {
  exit_code: number
  cancelled?: boolean
  error?: string
}

export type OrderSide = 'BUY' | 'SELL' | 'SHORT' | 'COVER'
export type OrderType = 'MARKET' | 'LIMIT'
export type OrderStatus = 'OPEN' | 'FILLED' | 'CANCELLED' | 'REJECTED'

export interface PaperOrderEvent {
  id: number
  order_id: number
  event_type: string
  message: string
  price: string | null
  quantity: string | null
  created_at: string
}

export interface PaperOrder {
  id: number
  account_id: number
  account_name: string
  symbol: string
  side: OrderSide
  order_type: OrderType
  quantity: string
  limit_price: string | null
  status: OrderStatus
  filled_qty: string
  avg_fill_price: string | null
  strategy: string
  fees: string
  realized_pnl: string
  notes: string
  created_at: string
  updated_at: string
  events?: PaperOrderEvent[]
}

export interface PaperLedgerEntry {
  id: number
  account_id: number
  account_name: string
  symbol: string
  entry_type: string
  amount: string
  description: string
  created_at: string
}

export interface DividendResult {
  symbol: string
  per_share: string
  entries: PaperLedgerEntry[]
  total: string
  skipped?: string[]
}

export interface LivePosition {
  symbol: string
  name: string
  price: number
  day_change_pct: number
  value_base: number
  weight_pct: number
  shares: number
}

export interface LiveSnapshot {
  server_time: string
  last_sync_at: string | null
  refreshing: boolean
  base_currency: string
  net_worth: number
  day_change_base: number
  day_change_pct: number
  cash_pct: number
  market_tape: MarketTapeItem[]
  positions: LivePosition[]
}

export interface MonitorPanelConfig {
  enabled: boolean
  span: number
}

export interface ServerMonitorLayout {
  id: number
  name: string
  config: { panels: Record<string, MonitorPanelConfig> }
  created_at: string
  updated_at: string
}

export interface WorkspaceParams {
  accountId: number
  range: TimeRange
  discoverCat: string
  discoverSort: string
  strategyId: number
  btSymbol: string
  btRange: TimeRange
  quoteSymbol: string
  quoteRange: TimeRange
}

export type ViewKey =
  | 'overview'
  | 'portfolio'
  | 'discover'
  | 'quant'
  | 'quote'
  | 'news'
  | 'inbox'
  | 'agent'
  | 'risk'
  | 'monitor'

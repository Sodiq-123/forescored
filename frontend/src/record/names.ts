/** Names people know for the assets on the public record. The CSV only has symbols. */
const NAMES: Record<string, string> = {
  AAPL: 'Apple', ADBE: 'Adobe', AMD: 'AMD', AMZN: 'Amazon', ASML: 'ASML', AVGO: 'Broadcom', AZN: 'AstraZeneca', BA: 'Boeing', BABA: 'Alibaba', BAC: 'Bank of America',
  BHP: 'BHP', 'BRK-B': 'Berkshire Hathaway', CAT: 'Caterpillar', COST: 'Costco', CRM: 'Salesforce', CSCO: 'Cisco', DIS: 'Disney', GOOGL: 'Alphabet', GS: 'Goldman Sachs', HD: 'Home Depot',
  HDB: 'HDFC Bank', HSBC: 'HSBC', INFY: 'Infosys', INTC: 'Intel', JNJ: 'Johnson & Johnson', JPM: 'JPMorgan Chase', KO: 'Coca-Cola', LLY: 'Eli Lilly', MA: 'Mastercard', MCD: 'McDonald’s',
  MELI: 'MercadoLibre', META: 'Meta', MSFT: 'Microsoft', NFLX: 'Netflix', NU: 'Nubank', NVDA: 'NVIDIA', NVO: 'Novo Nordisk', ORCL: 'Oracle', PEP: 'PepsiCo', PG: 'Procter & Gamble',
  PLTR: 'Palantir', RIO: 'Rio Tinto', SAP: 'SAP', SE: 'Sea', SHEL: 'Shell', SHOP: 'Shopify', SONY: 'Sony', TM: 'Toyota', TSLA: 'Tesla', TSM: 'TSMC',
  UBER: 'Uber', UL: 'Unilever', UNH: 'UnitedHealth', V: 'Visa', WMT: 'Walmart', XOM: 'ExxonMobil',
  SPY: 'S&P 500 fund', QQQ: 'Nasdaq 100 fund', IWM: 'US small companies fund', DIA: 'Dow Jones fund', EFA: 'Developed markets fund', EEM: 'Emerging markets fund', VGK: 'Europe fund', EWJ: 'Japan fund',
  FXI: 'China fund', INDA: 'India fund', EWZ: 'Brazil fund', EWU: 'UK fund', EWG: 'Germany fund', TLT: 'US government bonds fund', HYG: 'High-yield bonds fund', GLD: 'Gold fund', SLV: 'Silver fund', USO: 'Oil fund',
  XLE: 'US energy fund', XLF: 'US banks fund', XLK: 'US technology fund', XLV: 'US health fund', SMH: 'Chip makers fund', ARKK: 'ARK Innovation fund',
  'BTC-USD': 'Bitcoin', 'ETH-USD': 'Ethereum', 'SOL-USD': 'Solana', 'BNB-USD': 'BNB', 'XRP-USD': 'XRP', 'ADA-USD': 'Cardano', 'DOGE-USD': 'Dogecoin', 'AVAX-USD': 'Avalanche', 'LINK-USD': 'Chainlink', 'DOT-USD': 'Polkadot',
  'LTC-USD': 'Litecoin', 'BCH-USD': 'Bitcoin Cash', 'TRX-USD': 'TRON', 'XLM-USD': 'Stellar', 'ATOM-USD': 'Cosmos', 'NEAR-USD': 'NEAR Protocol',
  'GC=F': 'Gold', 'SI=F': 'Silver', 'CL=F': 'Oil', 'NG=F': 'Natural gas', 'HG=F': 'Copper', 'PL=F': 'Platinum', 'ZC=F': 'Corn', 'ZW=F': 'Wheat', 'ZS=F': 'Soybeans', 'KC=F': 'Coffee',
}
const short = (symbol: string) => symbol.replace(/-USD$|=F$/, '')

export const assetName = (symbol: string) => NAMES[symbol] ?? short(symbol)
/** The symbol to show after the name; '' when it adds nothing. */
export const assetTicker = (symbol: string) => (assetName(symbol) === short(symbol) ? '' : short(symbol))

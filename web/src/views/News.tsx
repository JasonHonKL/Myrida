import { useDeferredValue, useMemo, useState } from 'react'
import { useTerminal } from '../store'
import type { NewsItem } from '../types'
import { Badge, EmptyState, Panel, ViewHeader } from '../components/ui'
import { Icon } from '../components/Icons'
import { mentionsTicker, money, num, pct, relativeTime, timeOfDay, tone } from '../format'

type NewsTab = 'top' | 'all' | 'mine' | 'tech' | 'macro'

const TABS: { key: NewsTab; label: string }[] = [
  { key: 'top', label: 'TOP' },
  { key: 'all', label: 'ALL WIRE' },
  { key: 'mine', label: 'MY TICKERS' },
  { key: 'tech', label: 'TECH' },
  { key: 'macro', label: 'MACRO' },
]

const TECH_WORDS = ['tech', 'ai ', 'chip', 'semiconductor', 'nvidia', 'apple', 'microsoft', 'tesla', 'meta', 'amazon', 'google', 'alphabet', 'software', 'cloud', 'data center', 'cyber', 'openai']
const MACRO_WORDS = ['fed', 'rate', 'inflation', 'treasury', 'yield', 'dollar', 'oil', 'gold', 'bitcoin', 'crypto', 'tariff', 'jobs', 'cpi', 'gdp', 'recession', 'central bank', 'ecb', 'boj']

function matches(item: NewsItem, words: string[]): boolean {
  const haystack = `${item.title} ${item.summary}`.toLowerCase()
  return words.some((word) => haystack.includes(word))
}

const MAJOR_SOURCES = ['reuters', 'bloomberg', 'wsj', 'wall street journal', 'financial times', 'ft.com', 'cnbc', 'marketwatch', 'associated press', 'barron']
const FINANCE_SOURCES = ['yahoo finance', 'nasdaq', 'investor\'s business daily', 'motley fool', 'benzinga', 'seeking alpha', 'business insider', 'forbes', 'fortune', 'investopedia', '24/7 wall st', 'thestreet', 'zacks', 'morningstar']

function newsQuality(item: NewsItem): number {
  const source = item.source.toLowerCase()
  let score = 0
  if (MAJOR_SOURCES.some((candidate) => source.includes(candidate))) score += 30
  else if (FINANCE_SOURCES.some((candidate) => source.includes(candidate))) score += 15
  const ageHours = Math.max(0, (Date.now() - new Date(item.published_at).getTime()) / 3_600_000)
  if (ageHours < 2) score += 14
  else if (ageHours < 6) score += 8
  else if (ageHours < 24) score += 3
  if (item.summary) score += 2
  return score
}

export function News() {
  const { data, news, newsFetchedAt, newsLoading, newsError, refreshNews, openSymbol, setView } = useTerminal()
  const [tab, setTab] = useState<NewsTab>('top')
  const [query, setQuery] = useState('')
  const deferredQuery = useDeferredValue(query)

  if (!data) return null

  const tickerSet = useMemo(() => {
    const set = new Set<string>()
    data.global_summary.Holdings.forEach((holding) => set.add(holding.Symbol.toUpperCase()))
    Object.keys(data.watchlist).forEach((symbol) => set.add(symbol.toUpperCase()))
    return set
  }, [data])

  const filtered = useMemo(() => {
    const term = deferredQuery.trim().toLowerCase()
    const base = news.filter((item) => {
      if (term) {
        const haystack = `${item.title} ${item.summary} ${item.source} ${(item.tickers ?? []).join(' ')}`.toLowerCase()
        if (!haystack.includes(term)) return false
      }
      if (tab === 'all' || tab === 'top') return true
      if (tab === 'mine') {
        const tickers = item.tickers ?? []
        if (tickers.some((ticker) => tickerSet.has(ticker.toUpperCase()))) return true
        return Array.from(tickerSet).some((ticker) => mentionsTicker(item.title, ticker))
      }
      if (tab === 'tech') return matches(item, TECH_WORDS)
      return matches(item, MACRO_WORDS)
    })
    if (tab === 'top') {
      return [...base].sort((a, b) => newsQuality(b) - newsQuality(a) || new Date(b.published_at).getTime() - new Date(a.published_at).getTime())
    }
    return base
  }, [news, deferredQuery, tab, tickerSet])

  const hero = tab === 'top' || tab === 'all' ? filtered[0] : undefined
  const feed = hero ? filtered.slice(1) : filtered

  const sources = useMemo(() => {
    const counts = new Map<string, number>()
    news.forEach((item) => counts.set(item.source, (counts.get(item.source) ?? 0) + 1))
    return Array.from(counts.entries()).sort((a, b) => b[1] - a[1]).slice(0, 6)
  }, [news])

  const mineStories = useMemo(
    () =>
      news.filter(
        (item) =>
          (item.tickers ?? []).some((ticker) => tickerSet.has(ticker.toUpperCase())) ||
          Array.from(tickerSet).some((ticker) => mentionsTicker(item.title, ticker)),
      ),
    [news, tickerSet],
  )

  const topStories = useMemo(
    () =>
      [...news]
        .sort((a, b) => newsQuality(b) - newsQuality(a) || new Date(b.published_at).getTime() - new Date(a.published_at).getTime())
        .slice(0, 5),
    [news],
  )

  const marketToneValue = useMemo(() => {
    const quoted = data.market_tape.filter((item) => item.has_quote)
    if (quoted.length === 0) return 0
    return quoted.reduce((sum, item) => sum + item.day_change_pct, 0) / quoted.length
  }, [data.market_tape])

  const advancers = data.market_tape.filter((item) => item.day_change_pct > 0).length
  const decliners = data.market_tape.filter((item) => item.day_change_pct < 0).length

  const bookTickers = useMemo(() => {
    const screener = new Map(data.screener_rows.map((row) => [row.Symbol, row]))
    const seen = new Set<string>()
    const out: { symbol: string; name: string; day: number; price: number }[] = []
    data.global_summary.Holdings.forEach((holding) => {
      if (seen.has(holding.Symbol)) return
      seen.add(holding.Symbol)
      const row = screener.get(holding.Symbol)
      out.push({
        symbol: holding.Symbol,
        name: holding.Name,
        day: row?.DayChangePct ?? num(holding.DayChangePct),
        price: row?.Price ?? num(holding.LatestPrice),
      })
    })
    Object.values(data.watchlist).forEach((item) => {
      if (seen.has(item.Symbol)) return
      seen.add(item.Symbol)
      const row = screener.get(item.Symbol)
      out.push({ symbol: item.Symbol, name: item.Name, day: row?.DayChangePct ?? 0, price: row?.Price ?? 0 })
    })
    return out.slice(0, 8)
  }, [data])

  return (
    <div className="view">
      <ViewHeader
        code="TOP"
        title="Market wire"
        subtitle={`${news.length} headlines · CNBC, MarketWatch & Google News wire · ${newsFetchedAt ? `updated ${relativeTime(newsFetchedAt)}` : 'waiting for first pull'}`}
        live={
          <span className="view-live">
            <span className={`live-dot ${newsLoading ? 'pulse' : ''}`} /> {newsLoading ? 'PULLING WIRE' : 'WIRE LIVE'}
          </span>
        }
        actions={
          <>
            <label className="search-control wire-search">
              <Icon name="search" size={14} />
              <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search headlines…" />
            </label>
            <button type="button" className="button" onClick={refreshNews} disabled={newsLoading}>
              <Icon name="refresh" size={15} className={newsLoading ? 'spin' : undefined} /> Refresh
            </button>
          </>
        }
      />

      <div className="news-tabs" role="tablist" aria-label="News category">
        {TABS.map((item) => (
          <button
            key={item.key}
            type="button"
            role="tab"
            aria-selected={tab === item.key}
            className={`news-tab ${tab === item.key ? 'active' : ''}`}
            onClick={() => setTab(item.key)}
          >
            {item.label}
            {item.key === 'top' && <span className="news-tab-count">{news.length}</span>}
            {item.key === 'mine' && <span className="news-tab-count">{mineStories.length}</span>}
          </button>
        ))}
        <span className="news-tab-note">Top ranked by source quality and recency · all wire remains chronological</span>
      </div>

      {newsError && news.length === 0 ? (
        <Panel>
          <EmptyState
            icon="offline"
            title="News wire unavailable"
            body={`${newsError}. The server could not reach the RSS feeds — quotes and portfolio data are unaffected.`}
            action={<button type="button" className="button" onClick={refreshNews}><Icon name="refresh" size={15} /> Retry wire</button>}
          />
        </Panel>
      ) : (
        <div className="news-layout">
          <div className="news-main">
            {hero && (
              <article className="news-hero">
                <div className="news-hero-top">
                  <Badge tone="accent" dot>TOP STORY</Badge>
                  <span className="news-hero-source">{hero.source}</span>
                  <span className="muted small">{timeOfDay(hero.published_at)} · {relativeTime(hero.published_at)}</span>
                </div>
                <a href={hero.link} target="_blank" rel="noreferrer" className="news-hero-headline">
                  {hero.title}
                </a>
                {hero.summary && <p className="news-hero-summary">{hero.summary}</p>}
                <div className="news-hero-foot">
                  <div className="ticker-chips">
                    {(hero.tickers ?? []).map((ticker) => (
                      <button key={ticker} type="button" className="ticker-chip" onClick={() => openSymbol(ticker)}>
                        {ticker}
                      </button>
                    ))}
                  </div>
                  <a href={hero.link} target="_blank" rel="noreferrer" className="text-button">
                    Open story <Icon name="external" size={13} />
                  </a>
                </div>
              </article>
            )}

            <div className="news-feed-head">
              <span className="eyebrow">{tab === 'top' ? 'TOP-RANKED WIRE · SOURCE QUALITY + RECENCY' : TABS.find((item) => item.key === tab)?.label}</span>
              <span className="muted small">{feed.length} stories</span>
            </div>

            {filtered.length === 0 ? (
              <Panel>
                <EmptyState
                  icon="news"
                  title={query ? 'No headlines match' : newsLoading ? 'Pulling the wire' : 'No stories in this tape'}
                  body={query ? 'Try a different keyword or switch tape.' : 'New headlines arrive on the next wire refresh.'}
                />
              </Panel>
            ) : (
              <div className="news-feed">
                {feed.map((item, index) => (
                  <article key={item.id} className="news-row">
                    <div className="news-row-index">{String(index + 1).padStart(2, '0')}</div>
                    <div className="news-row-body">
                      <div className="news-row-meta">
                        <span className="news-source">{item.source}</span>
                        <span>{timeOfDay(item.published_at)}</span>
                        <span className="muted">{relativeTime(item.published_at)}</span>
                        {(item.tickers ?? []).map((ticker) => (
                          <button key={ticker} type="button" className="ticker-chip small" onClick={() => openSymbol(ticker)}>
                            {ticker}
                          </button>
                        ))}
                      </div>
                      <a href={item.link} target="_blank" rel="noreferrer" className="news-row-title">
                        {item.title}
                      </a>
                      {item.summary && <p className="news-row-summary">{item.summary}</p>}
                    </div>
                    <a href={item.link} target="_blank" rel="noreferrer" className="news-row-open" aria-label="Open story">
                      <Icon name="external" size={14} />
                    </a>
                  </article>
                ))}
              </div>
            )}
          </div>

          <aside className="news-rail">
            <Panel title="Top stories" code="TOP5" flush>
              <div className="top-story-list">
                {topStories.map((item, index) => (
                  <a key={item.id} href={item.link} target="_blank" rel="noreferrer" className="top-story">
                    <span className="top-story-rank">{index + 1}</span>
                    <span className="top-story-copy">
                      <b>{item.title}</b>
                      <small>{item.source} · {relativeTime(item.published_at)}</small>
                    </span>
                  </a>
                ))}
                {news.length === 0 && <div className="muted small pad">No wire stories yet.</div>}
              </div>
            </Panel>

            <Panel title="Market tone" code="TONE">
              <div className={`tone-big tone-${tone(marketToneValue)}`}>
                {marketToneValue >= 0 ? '+' : ''}{marketToneValue.toFixed(2)}%
              </div>
              <div className="tone-bar">
                <span className="tone-bar-up" style={{ width: `${(advancers / Math.max(1, advancers + decliners)) * 100}%` }} />
              </div>
              <div className="tone-split">
                <span className="tone-pos">{advancers} advancing</span>
                <span className="tone-neg">{decliners} declining</span>
              </div>
              <div className="tape-mini">
                {data.market_tape.map((item) => (
                  <button key={item.symbol} type="button" className="tape-mini-row" onClick={() => openSymbol(item.symbol)}>
                    <span>{item.symbol}</span>
                    <b>{item.has_quote ? item.price.toFixed(2) : '—'}</b>
                    <span className={`tone-${tone(item.day_change_pct)}`}>{pct(item.day_change_pct)}</span>
                  </button>
                ))}
              </div>
            </Panel>

            <Panel title="Your book" code="BOOK" flush>
              <div className="book-ticker-list">
                {bookTickers.map((item) => (
                  <button key={item.symbol} type="button" className="book-ticker" onClick={() => openSymbol(item.symbol)}>
                    <span className="book-symbol">{item.symbol}</span>
                    <span className="book-name">{item.name}</span>
                    <span className="book-price">{item.price > 0 ? money(item.price, { currency: data.base_currency }) : '—'}</span>
                    <span className={`tone-${tone(item.day)}`}>{pct(item.day)}</span>
                  </button>
                ))}
                {bookTickers.length === 0 && <div className="muted small pad">Holdings and watchlist will appear here.</div>}
              </div>
            </Panel>

            <Panel title="Wire sources" code="SRC">
              <div className="source-list">
                {sources.map(([source, count]) => (
                  <div key={source} className="source-row">
                    <span>{source}</span>
                    <span className="muted">{count}</span>
                  </div>
                ))}
              </div>
              <button type="button" className="text-button" onClick={() => setView('inbox')}>
                Read desk brief <Icon name="arrow-up-right" size={13} />
              </button>
            </Panel>
          </aside>
        </div>
      )}
    </div>
  )
}

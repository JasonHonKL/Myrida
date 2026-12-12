import { lazy } from 'react'
import type { ViewKey } from './types'

// Overview stays in the initial chunk; every other workspace is split and
// fetched on demand (or on nav hover/focus) to keep first paint small.
export const Portfolio = lazy(() => import('./views/Portfolio').then((module) => ({ default: module.Portfolio })))
export const Discover = lazy(() => import('./views/Discover').then((module) => ({ default: module.Discover })))
export const QuantLab = lazy(() => import('./views/QuantLab').then((module) => ({ default: module.QuantLab })))
export const Quote = lazy(() => import('./views/Quote').then((module) => ({ default: module.Quote })))
export const News = lazy(() => import('./views/News').then((module) => ({ default: module.News })))
export const Inbox = lazy(() => import('./views/Inbox').then((module) => ({ default: module.Inbox })))
export const Agent = lazy(() => import('./views/Agent').then((module) => ({ default: module.Agent })))
export const Risk = lazy(() => import('./views/Risk').then((module) => ({ default: module.Risk })))
export const Monitor = lazy(() => import('./views/Monitor').then((module) => ({ default: module.Monitor })))

const loaders: Record<ViewKey, () => Promise<unknown>> = {
  overview: () => Promise.resolve(),
  portfolio: () => import('./views/Portfolio'),
  discover: () => import('./views/Discover'),
  quant: () => import('./views/QuantLab'),
  quote: () => import('./views/Quote'),
  news: () => import('./views/News'),
  inbox: () => import('./views/Inbox'),
  agent: () => import('./views/Agent'),
  risk: () => import('./views/Risk'),
  monitor: () => import('./views/Monitor'),
}

export function prefetchView(view: ViewKey): void {
  void loaders[view]()
}

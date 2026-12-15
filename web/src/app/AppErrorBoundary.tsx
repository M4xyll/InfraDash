import i18n from 'i18next'
import { Component, type ErrorInfo, type ReactNode } from 'react'

interface State {
  failed: boolean
}

/**
 * Last-resort boundary around the whole app (providers included). Route
 * errors are handled by the router's errorElement; this only catches what
 * happens outside it. Hook-free on purpose.
 */
export class AppErrorBoundary extends Component<{ children: ReactNode }, State> {
  override state: State = { failed: false }

  static getDerivedStateFromError(): State {
    return { failed: true }
  }

  override componentDidCatch(error: Error, info: ErrorInfo): void {
    console.error(error, info.componentStack)
  }

  override render() {
    if (!this.state.failed) return this.props.children
    return (
      <div role="alert" className="grid min-h-dvh place-items-center bg-bg px-6 text-center">
        <div className="flex max-w-md flex-col items-center gap-3">
          <h1 className="text-2xl font-display text-fg">{i18n.t('layout:crash.title')}</h1>
          <p className="text-base text-fg-subtle">{i18n.t('layout:crash.description')}</p>
          <button
            type="button"
            onClick={() => window.location.reload()}
            className="mt-3 inline-flex h-9 items-center rounded-md bg-accent px-4 text-sm font-medium text-accent-fg hover:bg-accent-hover"
          >
            {i18n.t('layout:crash.reload')}
          </button>
        </div>
      </div>
    )
  }
}

import { Component, type ReactNode } from 'react'

/** Keeps the menu usable when a page crashes or its code can't be downloaded
 * (for example after an update). Moving to another page clears the error. */
export class ErrorBoundary extends Component<{ page: string; children: ReactNode }, { error: Error | null; page: string }> {
  state = { error: null as Error | null, page: this.props.page }

  static getDerivedStateFromError(error: Error) {
    return { error }
  }

  static getDerivedStateFromProps(props: { page: string }, state: { page: string }) {
    return props.page === state.page ? null : { page: props.page, error: null }
  }

  render() {
    if (!this.state.error) return this.props.children
    return (
      <div className="callout bad" role="alert">
        This page couldn’t be shown: {this.state.error.message}
        <div style={{ marginTop: 8 }}><button onClick={() => window.location.reload()}>Reload</button></div>
      </div>
    )
  }
}

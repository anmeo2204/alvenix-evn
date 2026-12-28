import {Component, type ErrorInfo, type ReactNode} from 'react'
import {Error500Page} from '@/pages/errors/Error500Page'
import {trackException} from '@/lib/analytics'

interface ErrorBoundaryProps {
    children: ReactNode
    /** When this value changes the boundary clears its error (e.g. the current pathname). */
    resetKey?: string
}

interface ErrorBoundaryState {
    hasError: boolean
}

/**
 * Top-level React error boundary. Catches render/lifecycle crashes anywhere below it, reports them to
 * analytics as a fatal `exception` (no-op unless analytics is enabled), and shows the immersive
 * `Error500Page` instead of a blank screen. Wraps `<Routes>` in App.tsx — it sits inside the shared
 * providers (Router / Layout / Motion / Toast), so the fallback has full context. Class component
 * because error boundaries have no hook equivalent (`getDerivedStateFromError`/`componentDidCatch`).
 */
export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
    state: ErrorBoundaryState = {hasError: false}

    static getDerivedStateFromError(): ErrorBoundaryState {
        return {hasError: true}
    }

    componentDidUpdate(prev: ErrorBoundaryProps): void {
        if (this.state.hasError && prev.resetKey !== this.props.resetKey) this.setState({hasError: false})
    }

    componentDidCatch(error: Error, info: ErrorInfo): void {
        const where = info.componentStack?.trim().split('\n')[0]?.trim()
        trackException(`${error.name}: ${error.message}${where ? ` (${where})` : ''}`, true)
    }

    render(): ReactNode {
        return this.state.hasError ? <Error500Page /> : this.props.children
    }
}

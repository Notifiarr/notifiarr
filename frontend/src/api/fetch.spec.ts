import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { getUi } from './fetch'

describe('getUi', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('waits for a caller timeout instead of aborting at 5 seconds', async () => {
    const fetchMock = vi.fn((_url: string, options: RequestInit) => {
      return new Promise((_resolve, reject) => {
        options.signal?.addEventListener('abort', () => {
          reject(new DOMException('Aborted', 'AbortError'))
        })
      })
    })
    vi.stubGlobal('fetch', fetchMock)

    const pending = getUi('tunnel/ping', true, 8000)

    await vi.advanceTimersByTimeAsync(5000)
    expect(fetchMock).toHaveBeenCalledOnce()
    const signal = fetchMock.mock.calls[0][1]?.signal as AbortSignal
    expect(signal.aborted).toBe(false)

    await vi.advanceTimersByTimeAsync(3000)
    await expect(pending).resolves.toEqual({ ok: false, body: 'request timed out' })
    expect(signal.aborted).toBe(true)
  })
})

import type { CandidateProtocol } from './api'

export function defaultProtocol(
  protocol: CandidateProtocol['protocol'],
  position: number,
): CandidateProtocol {
  return {
    protocol,
    position,
    supports_stream: true,
    supports_tools: true,
    supports_parallel_tools: true,
    effort_levels: [],
    supports_stream_usage: protocol === 'chat_completions',
  }
}

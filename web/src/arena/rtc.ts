import { type ClientMsg, type ServerMsg, send } from './socket'

// The match's fast lane (docs/arena.md, Architecture): a WebRTC data
// channel the server opens — unordered, no retransmits — for the state
// frames and the inputs; the WebSocket signals it and stays the fallback.

export interface FastLane {
  // Sends on the channel when open; false means the socket should.
  send: (m: ClientMsg) => boolean
  close: () => void
}

const GATHER_WAIT = 1500 // ms to wait for the browser's candidates before answering

// Asks the server for the lane and wires the answer; frames arriving on
// the channel go to onMessage like the socket's. Returns null where the
// browser has no WebRTC.
export function openFastLane(ws: WebSocket, onMessage: (m: ServerMsg) => void, onOpen?: (open: boolean) => void): FastLane | null {
  if (typeof RTCPeerConnection === 'undefined') return null
  let pc: RTCPeerConnection | null = null
  let dc: RTCDataChannel | null = null

  // The server's offer arrives as an `rtc` message on the socket.
  const onSocketMessage = async (event: MessageEvent) => {
    let m: { type?: string; sdp?: string }
    try {
      m = JSON.parse(String(event.data))
    } catch {
      return
    }
    if (m.type !== 'rtc' || !m.sdp || pc) return
    pc = new RTCPeerConnection({ iceServers: [{ urls: 'stun:stun.l.google.com:19302' }] })
    pc.ondatachannel = (e) => {
      dc = e.channel
      dc.binaryType = 'arraybuffer'
      dc.onmessage = (ev) => {
        try {
          onMessage(JSON.parse(typeof ev.data === 'string' ? ev.data : new TextDecoder().decode(ev.data)) as ServerMsg)
        } catch {
          // A frame that is not JSON is dropped.
        }
      }
      dc.onopen = () => onOpen?.(true)
      dc.onclose = () => {
        dc = null
        onOpen?.(false)
      }
    }
    try {
      await pc.setRemoteDescription({ type: 'offer', sdp: m.sdp })
      await pc.setLocalDescription(await pc.createAnswer())
      await new Promise<void>((resolve) => {
        if (pc!.iceGatheringState === 'complete') return resolve()
        const timer = setTimeout(resolve, GATHER_WAIT)
        pc!.onicegatheringstatechange = () => {
          if (pc!.iceGatheringState === 'complete') {
            clearTimeout(timer)
            resolve()
          }
        }
      })
      if (pc.localDescription && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'rtc', sdp: pc.localDescription.sdp }))
    } catch {
      pc.close()
      pc = null
    }
  }
  ws.addEventListener('message', (e) => void onSocketMessage(e))
  send(ws, { type: 'rtc' })

  return {
    send: (m) => {
      if (!dc || dc.readyState !== 'open') return false
      dc.send(JSON.stringify(m))
      return true
    },
    close: () => {
      dc?.close()
      pc?.close()
      dc = null
      pc = null
    },
  }
}

// 问答接口压测：20 并发 / 30s，错误率 <1%，P95 首字 ≤3.5s。
//
// 说明：k6 不提供逐帧流式回调，这里用 `http_req_waiting`（TTFB，即首字节/首帧到达时间）
// 作为「首字延迟」的近似指标，并在测试报告中注明该口径。

import http from 'k6/http'
import { check } from 'k6'

export const options = {
  scenarios: {
    chat: {
      executor: 'constant-vus',
      vus: Number(__ENV.VUS || 20),
      duration: __ENV.DURATION || '30s',
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_waiting: ['p(95)<3500'],
  },
}

const BASE = __ENV.BASE_URL || 'http://127.0.0.1:8080'
const QUESTIONS = ['怎么申请退款？', '发票怎么开？', '配送需要多久？', '如何联系人工客服？']

export default function () {
  const question = QUESTIONS[__ITER % QUESTIONS.length]
  const payload = JSON.stringify({ app_type: 'customer', question })

  const response = http.post(`${BASE}/api/v1/chat/stream`, payload, {
    headers: {
      'Content-Type': 'application/json',
      'X-App-Type': 'customer',
      'X-Anon-Id': `k6-anon-${__VU}`,
    },
    timeout: '60s',
    tags: { endpoint: 'chat_stream' },
  })

  check(response, {
    'status is 200': (res) => res.status === 200,
    'has refs frame': (res) => typeof res.body === 'string' && res.body.includes('"type":"refs"'),
    'has done frame': (res) => typeof res.body === 'string' && res.body.includes('[DONE]'),
  })
}

import http from "k6/http";
import { check, sleep } from "k6";

// Referensi uji beban staging (jalankan dari mesin terpisah sesuai PRODUCTION_DEPLOYMENT_RULES.md).
// Contoh: k6 run -e BASE_URL=https://api.smpn29jkt.sch.id scripts/loadtest/k6_smoke.js
export const options = {
  stages: [
    { duration: "30s", target: 200 },
    { duration: "1m", target: 1000 },
    { duration: "30s", target: 0 },
  ],
  thresholds: {
    http_req_duration: ["p(95)<500"],
    http_req_failed: ["rate<0.01"],
  },
};

const BASE_URL = __ENV.BASE_URL || "http://127.0.0.1:8080";

export default function () {
  const health = http.get(`${BASE_URL}/health`);
  check(health, { "health status is 200": (r) => r.status === 200 });

  const home = http.get(`${BASE_URL}/api/v1/public/home`);
  check(home, { "public home status is 200": (r) => r.status === 200 });

  sleep(0.5);
}

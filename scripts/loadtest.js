import http from "k6/http";
import { check, sleep } from "k6";

const apiUrl = __ENV.API_URL || "http://localhost:8080";
const apiKey = __ENV.API_KEY || "";

if (!apiKey) {
  throw new Error("API_KEY is required");
}

export const options = {
  vus: 5,
  duration: "30s",
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<500"],
  },
};

export default function () {
  const res = http.get(`${apiUrl}/v1/files?limit=10`, {
    headers: { "X-API-Key": apiKey },
  });

  check(res, {
    "status is 200": (r) => r.status === 200,
  });

  sleep(1);
}

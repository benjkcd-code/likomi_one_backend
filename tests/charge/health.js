import http from 'k6/http';
import { check } from 'k6';

export const options = {
  scenarios: {
    health: {
      executor: 'constant-vus',
      vus: 5,
      duration: '30s',
    },
  },
};

export default function () {
  const response = http.get(`${__ENV.BASE_URL || 'http://localhost:8080'}/api/v1/health/live`);
  check(response, {
    'health live répond 200': (res) => res.status === 200,
    'health live renvoie du JSON': (res) => res.headers['Content-Type'].includes('application/json'),
  });
}

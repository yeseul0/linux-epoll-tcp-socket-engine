import ws from 'k6/ws';
import { check } from 'k6';

export let options = {
  stages: [
    { duration: '10s', target: 1000 }, //target VU 수
    { duration: '10s', target: 5000 },
    { duration: '10s', target: 10000 },
    { duration: '30s', target: 10000 }, // 유지
    { duration: '10s', target: 0 },
  ],
};

export default function () {
  const res = ws.connect('ws://localhost:8080', {}, function (socket) {
    socket.on('open', () => {
      socket.send(JSON.stringify({ action: 'subscribe', stock_code: '005930' }));
    });
    socket.on('error', (e) => {
      console.error('ws error:', e);
    });
    socket.setTimeout(() => socket.close(), 60000);
  });

  check(res, { 'connected': (r) => r && r.status === 101 });
}

declare const receipt: unknown;
import Fastify from 'fastify';
const app=Fastify();
app.post('/fees/:id', async () => (receipt));

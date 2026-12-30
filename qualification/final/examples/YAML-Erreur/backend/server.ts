import Fastify from 'fastify';
const app=Fastify();
app.post('/payments', async (request,reply) => reply.code(200).send({receipt:{id:'42'}}));

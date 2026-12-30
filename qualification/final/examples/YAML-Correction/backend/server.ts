import Fastify from 'fastify';
const app=Fastify();
app.post('/payments', async (request,reply) => reply.code(201).send({receipt:{id:42}}));

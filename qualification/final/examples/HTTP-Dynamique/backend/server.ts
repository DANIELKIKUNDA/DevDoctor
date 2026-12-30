import Fastify from 'fastify';
const app=Fastify();
app.get('/payments', async (request,reply) => reply.code(202).send({pending:true}));

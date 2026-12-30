import Fastify from 'fastify';
const app=Fastify();
app.post('/fees/:id', async () => ({receiptId:42,accepted:true}));

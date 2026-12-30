import Fastify from 'fastify';
const app = Fastify();
app.post('/fees', async () => ({ok:true}));
app.get('/students/:id', async () => ({name:'Demo'}));

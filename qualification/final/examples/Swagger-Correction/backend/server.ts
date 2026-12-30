import express from 'express';
const app=express();
app.post('/fees/:id', (req,res) => res.json({receiptId:42,accepted:true}));

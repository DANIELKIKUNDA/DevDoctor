declare const receipt: unknown;
import express from 'express';
const app=express();
app.post('/fees/:id', (req,res) => res.json(receipt));

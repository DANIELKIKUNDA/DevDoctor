fetch('/payments', {method:'POST', headers:{'Content-Type':'application/json'},
  body:JSON.stringify({student:{name:42},items:[{amount:50},{amount:'10'}]})});

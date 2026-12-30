fetch('/payments', {method:'POST', headers:{'Content-Type':'application/json'},
  body:JSON.stringify({student:{id:3},items:[{amount:50},{amount:10}]})});

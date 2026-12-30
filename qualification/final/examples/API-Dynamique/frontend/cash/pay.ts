export function pay(data:unknown){return fetch('/fees',{method:'POST',body:JSON.stringify(data)});}

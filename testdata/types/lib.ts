export class Client { send(x: number) {} #id = 1; }
export class SubClient extends Client { #sub = 1; }
export class Box<T> { constructor(public value: T) {} send(x: number) {} #id = 1; }
export class NumberBox extends Box<number> {}
export default class Other { send(x: number) {} #id = 1; }

// Joins standard input and output to the pedal's Bluetooth service, until the
// pedal goes away.
import CoreBluetooth
import Foundation

let service = CBUUID(string: "5f7a0001-8d4e-4b0f-9c57-73746f6d7069")
let toPedal = CBUUID(string: "5f7a0002-8d4e-4b0f-9c57-73746f6d7069")
let toPhone = CBUUID(string: "5f7a0003-8d4e-4b0f-9c57-73746f6d7069")

class Bridge: NSObject, CBCentralManagerDelegate, CBPeripheralDelegate {
  var central: CBCentralManager!
  var pedal: CBPeripheral?
  var writer: CBCharacteristic?
  var out = Data()
  let input = DispatchSource.makeReadSource(fileDescriptor: 0, queue: .main)
  var paused = false

  override init() {
    super.init()
    input.setEventHandler { [self] in
      var b = [UInt8](repeating: 0, count: 4096)
      let n = read(0, &b, b.count)
      if n <= 0 { exit(0) }
      out.append(contentsOf: b[..<n])
      flush()
      if out.count > 32768 && !paused {
        paused = true
        input.suspend()
      }
    }
    input.resume()
    central = CBCentralManager(delegate: self, queue: .main)
  }

  func centralManagerDidUpdateState(_ c: CBCentralManager) {
    if c.state == .poweredOn { c.scanForPeripherals(withServices: [service]) }
  }

  func centralManager(
    _ c: CBCentralManager, didDiscover p: CBPeripheral, advertisementData _: [String: Any],
    rssi _: NSNumber
  ) {
    c.stopScan()
    pedal = p
    p.delegate = self
    c.connect(p)
  }

  func centralManager(_: CBCentralManager, didConnect p: CBPeripheral) {
    p.discoverServices([service])
  }
  func centralManager(_: CBCentralManager, didFailToConnect _: CBPeripheral, error _: Error?) {
    exit(1)
  }
  func centralManager(_: CBCentralManager, didDisconnectPeripheral _: CBPeripheral, error _: Error?)
  { exit(1) }

  func peripheral(_ p: CBPeripheral, didDiscoverServices _: Error?) {
    if let s = p.services?.first { p.discoverCharacteristics([toPedal, toPhone], for: s) }
  }

  func peripheral(_ p: CBPeripheral, didDiscoverCharacteristicsFor s: CBService, error _: Error?) {
    if let c = s.characteristics?.first(where: { $0.uuid == toPhone }) {
      p.setNotifyValue(true, for: c)
    }
  }

  func peripheral(
    _ p: CBPeripheral, didUpdateNotificationStateFor c: CBCharacteristic, error _: Error?
  ) {
    writer = c.service?.characteristics?.first(where: { $0.uuid == toPedal })
    flush()
  }

  func peripheral(_: CBPeripheral, didUpdateValueFor c: CBCharacteristic, error _: Error?) {
    if let d = c.value { FileHandle.standardOutput.write(d) }
  }

  func peripheralIsReady(toSendWriteWithoutResponse _: CBPeripheral) { flush() }

  func flush() {
    guard let pedal, let writer else { return }
    let n = pedal.maximumWriteValueLength(for: .withoutResponse)
    while !out.isEmpty && pedal.canSendWriteWithoutResponse {
      pedal.writeValue(Data(out.prefix(n)), for: writer, type: .withoutResponse)
      out = Data(out.dropFirst(n))
    }
    if paused && out.count < 8192 {
      paused = false
      input.resume()
    }
  }
}

signal(SIGPIPE, SIG_IGN)
let bridge = Bridge()
RunLoop.main.run()

// SPDX-License-Identifier: MIT
// Versión de compilador fijada: 0.8.19 usa por defecto evmVersion "paris" (sin PUSH0),
// así que el bytecode se puede desplegar en cualquier red EVM, incluidas las que no
// tienen Shanghai/Cancun. Compilar con optimizer activado.
pragma solidity 0.8.19;

/// @title BatchDisperse
/// @notice Envío masivo de moneda nativa y tokens ERC20.
/// @dev Contrato sin estado, sin owner y sin eventos. Invariante de seguridad: en cada
///      llamada sale del contrato exactamente lo que el llamante ha aportado, así que
///      la reentrada no puede tocar fondos ajenos. Todo lo que no cuadre revierte el lote
///      entero. Compatible con tokens que no devuelven bool (USDT en Ethereum).
///      Para tokens con comisión por transferencia (tax) usar `disperseTokenDirect`.
contract BatchDisperse {
  error LengthMismatch(); // 0xff633a38
  error ValueMismatch();  // 0xdd8e4af7
  error Overflow();       // 0x35278d12
  error TransferFailed(); // 0x90b8ec18
  error NotAContract();   // 0x09ee12d5

  /// @notice Envía `amounts[i]` de moneda nativa a `recipients[i]`.
  /// @dev msg.value debe ser exactamente la suma de `amounts`.
  function disperseNative(address[] calldata recipients, uint256[] calldata amounts) external payable {
    assembly ("memory-safe") {
      if iszero(eq(recipients.length, amounts.length)) {
        mstore(0x00, 0xff633a38)
        revert(0x1c, 0x04)
      }
      let total := 0
      let a := amounts.offset
      let r := recipients.offset
      let end := add(r, shl(5, recipients.length))
      for {} lt(r, end) {} {
        let amount := calldataload(a)
        total := add(total, amount)
        if lt(total, amount) {
          mstore(0x00, 0x35278d12)
          revert(0x1c, 0x04)
        }
        // Sin copiar returndata: evita el "returnbomb" de un destinatario malicioso.
        if iszero(call(gas(), calldataload(r), amount, 0x00, 0x00, 0x00, 0x00)) {
          mstore(0x00, 0x90b8ec18)
          revert(0x1c, 0x04)
        }
        r := add(r, 0x20)
        a := add(a, 0x20)
      }
      // Se comprueba al final: si no cuadra, revierte todo lo enviado.
      if iszero(eq(total, callvalue())) {
        mstore(0x00, 0xdd8e4af7)
        revert(0x1c, 0x04)
      }
    }
  }

  /// @notice Envía la misma cantidad `amount` de moneda nativa a cada destinatario.
  /// @dev msg.value debe ser exactamente `amount * recipients.length`.
  function disperseNativeSimple(address[] calldata recipients, uint256 amount) external payable {
    assembly ("memory-safe") {
      let total := mul(amount, recipients.length)
      if iszero(eq(div(total, recipients.length), amount)) {
        // div por 0 da 0: con lista vacía solo pasa si amount == 0, y entonces total == 0.
        if recipients.length {
          mstore(0x00, 0x35278d12)
          revert(0x1c, 0x04)
        }
      }
      if iszero(eq(total, callvalue())) {
        mstore(0x00, 0xdd8e4af7)
        revert(0x1c, 0x04)
      }
      let r := recipients.offset
      let end := add(r, shl(5, recipients.length))
      for {} lt(r, end) { r := add(r, 0x20) } {
        if iszero(call(gas(), calldataload(r), amount, 0x00, 0x00, 0x00, 0x00)) {
          mstore(0x00, 0x90b8ec18)
          revert(0x1c, 0x04)
        }
      }
    }
  }

  /// @notice Envía `amounts[i]` de `token` a `recipients[i]`.
  /// @dev Requiere allowance >= suma de `amounts` para este contrato.
  function disperseToken(address token, address[] calldata recipients, uint256[] calldata amounts) external {
    uint256 total;
    uint256 amountsOffset;
    assembly ("memory-safe") {
      if iszero(eq(recipients.length, amounts.length)) {
        mstore(0x00, 0xff633a38)
        revert(0x1c, 0x04)
      }
      amountsOffset := amounts.offset
      let a := amountsOffset
      let end := add(a, shl(5, amounts.length))
      for {} lt(a, end) { a := add(a, 0x20) } {
        let amount := calldataload(a)
        total := add(total, amount)
        if lt(total, amount) {
          mstore(0x00, 0x35278d12)
          revert(0x1c, 0x04)
        }
      }
    }
    _pullAndSend(token, total, recipients, amountsOffset, 0);
  }

  /// @notice Envía la misma cantidad `amount` de `token` a cada destinatario.
  /// @dev Requiere allowance >= `amount * recipients.length` para este contrato.
  function disperseTokenSimple(address token, address[] calldata recipients, uint256 amount) external {
    uint256 total;
    assembly ("memory-safe") {
      total := mul(amount, recipients.length)
      if iszero(eq(div(total, recipients.length), amount)) {
        if recipients.length {
          mstore(0x00, 0x35278d12)
          revert(0x1c, 0x04)
        }
      }
    }
    _pullAndSend(token, total, recipients, 0, amount);
  }

  /// @notice Envía `amounts[i]` de `token` a `recipients[i]` con un `transferFrom` directo
  ///         del llamante a cada destinatario, sin pasar por este contrato.
  /// @dev Para tokens con comisión por transferencia (tax), con los que `disperseToken`
  ///      revierte. Cada destinatario recibe `amounts[i]` menos la comisión del token.
  ///      Algo más cara que `disperseToken` en lotes grandes (el token actualiza el
  ///      allowance en cada envío). Requiere allowance >= suma de `amounts`.
  function disperseTokenDirect(address token, address[] calldata recipients, uint256[] calldata amounts) external {
    assembly ("memory-safe") {
      if iszero(eq(recipients.length, amounts.length)) {
        mstore(0x00, 0xff633a38)
        revert(0x1c, 0x04)
      }
      if iszero(extcodesize(token)) {
        mstore(0x00, 0x09ee12d5)
        revert(0x1c, 0x04)
      }

      let m := mload(0x40)

      // transferFrom(msg.sender, recipient, amount): selector y emisor se escriben una sola vez.
      mstore(m, 0x23b872dd00000000000000000000000000000000000000000000000000000000)
      mstore(add(m, 0x04), caller())
      let a := amounts.offset
      let r := recipients.offset
      let end := add(r, shl(5, recipients.length))
      for {} lt(r, end) {} {
        mstore(add(m, 0x24), calldataload(r))
        mstore(add(m, 0x44), calldataload(a))
        mstore(0x00, 0)
        if iszero(and(or(eq(mload(0x00), 1), iszero(returndatasize())), call(gas(), token, 0, m, 0x64, 0x00, 0x20))) {
          mstore(0x00, 0x90b8ec18)
          revert(0x1c, 0x04)
        }
        r := add(r, 0x20)
        a := add(a, 0x20)
      }
    }
  }

  /// @dev Cobra `total` al llamante y lo reparte. Si `amountsOffset` es 0 se envía
  ///      `fixedAmount` a todos; si no, se lee cada cantidad del calldata en ese offset
  ///      (un array calldata nunca empieza en 0, el selector ocupa los 4 primeros bytes).
  function _pullAndSend(address token, uint256 total, address[] calldata recipients, uint256 amountsOffset, uint256 fixedAmount) private {
    assembly ("memory-safe") {
      // Sin código, una llamada "tiene éxito" sin devolver nada: hay que rechazarlo.
      // Además calienta la dirección del token y abarata las llamadas siguientes.
      if iszero(extcodesize(token)) {
        mstore(0x00, 0x09ee12d5)
        revert(0x1c, 0x04)
      }

      // Se usa memoria libre sin reservarla: nada más la usa después.
      let m := mload(0x40)

      // transferFrom(msg.sender, address(this), total)
      mstore(m, 0x23b872dd00000000000000000000000000000000000000000000000000000000)
      mstore(add(m, 0x04), caller())
      mstore(add(m, 0x24), address())
      mstore(add(m, 0x44), total)
      // Éxito = no revierte Y (no devuelve nada O devuelve true). Yul evalúa los argumentos
      // de derecha a izquierda, así que call() se ejecuta antes que mload/returndatasize.
      mstore(0x00, 0)
      if iszero(and(or(eq(mload(0x00), 1), iszero(returndatasize())), call(gas(), token, 0, m, 0x64, 0x00, 0x20))) {
        mstore(0x00, 0x90b8ec18)
        revert(0x1c, 0x04)
      }

      // transfer(recipient, amount): el selector se escribe una sola vez fuera del bucle.
      mstore(m, 0xa9059cbb00000000000000000000000000000000000000000000000000000000)
      mstore(add(m, 0x24), fixedAmount)
      let r := recipients.offset
      let end := add(r, shl(5, recipients.length))
      for {} lt(r, end) { r := add(r, 0x20) } {
        mstore(add(m, 0x04), calldataload(r))
        if amountsOffset {
          mstore(add(m, 0x24), calldataload(amountsOffset))
          amountsOffset := add(amountsOffset, 0x20)
        }
        mstore(0x00, 0)
        if iszero(and(or(eq(mload(0x00), 1), iszero(returndatasize())), call(gas(), token, 0, m, 0x44, 0x00, 0x20))) {
          mstore(0x00, 0x90b8ec18)
          revert(0x1c, 0x04)
        }
      }
    }
  }
}

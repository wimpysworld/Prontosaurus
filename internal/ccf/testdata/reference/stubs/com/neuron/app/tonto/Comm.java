package com.neuron.app.tonto;

/** Replaces Tonto's serial port class. Every method refuses to run. */
class Comm
{
	static Comm scanForPronto(ITaskStatus status)
	{
		throw new UnsupportedOperationException("serial code is excluded");
	}

	byte[] getCCF(ITaskStatus status)
	{
		throw new UnsupportedOperationException("serial code is excluded");
	}

	void setCCF(byte b[], ITaskStatus status)
	{
		throw new UnsupportedOperationException("serial code is excluded");
	}

	int getPossible()
	{
		throw new UnsupportedOperationException("serial code is excluded");
	}
}
